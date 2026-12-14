package remediator

import (
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/adrianozp/kalzone/internal/envfile"
)

type Config struct {
	Addr       string
	Secret     string
	KalzoneURL string
	Token      string
	DiscordURL string
	Run        RunConfig
}

type RunConfig struct {
	Claude      string
	Model       string
	MaxTurns    int
	Timeout     time.Duration
	Credentials []string
}

var credentialNames = []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY"}

var errMissing = errors.New("remediator: REMEDIATOR_SECRET, REMEDIATOR_KALZONE_URL and REMEDIATOR_KALZONE_TOKEN are required")

func LoadConfig() (Config, error) {
	secrets, err := readSecrets("REMEDIATOR_SECRET", "REMEDIATOR_KALZONE_TOKEN", "REMEDIATOR_DISCORD_WEBHOOK_URL")
	if err != nil {
		return Config{}, err
	}
	run, err := loadRun()
	if err != nil {
		return Config{}, err
	}
	cfg := Config{
		Addr: env("REMEDIATOR_ADDR", ":8080"), Secret: secrets[0], KalzoneURL: os.Getenv("REMEDIATOR_KALZONE_URL"),
		Token: secrets[1], DiscordURL: secrets[2], Run: run,
	}
	if cfg.Secret == "" || cfg.KalzoneURL == "" || cfg.Token == "" {
		return Config{}, errMissing
	}
	return cfg, nil
}

func loadRun() (RunConfig, error) {
	credentials, err := readCredentials()
	timeout, timeoutErr := time.ParseDuration(env("REMEDIATOR_RUN_TIMEOUT", "15m"))
	turns, turnsErr := strconv.Atoi(env("REMEDIATOR_MAX_TURNS", "60"))
	if err := errors.Join(err, timeoutErr, turnsErr); err != nil {
		return RunConfig{}, err
	}
	return RunConfig{
		Claude: env("REMEDIATOR_CLAUDE", "claude"), Model: env("REMEDIATOR_MODEL", "sonnet"),
		MaxTurns: turns, Timeout: timeout, Credentials: credentials,
	}, nil
}

func readCredentials() ([]string, error) {
	values, err := readSecrets(credentialNames...)
	var credentials []string
	for i, value := range values {
		if value != "" {
			credentials = append(credentials, credentialNames[i]+"="+value)
		}
	}
	return credentials, err
}

func readSecrets(names ...string) ([]string, error) {
	values := make([]string, len(names))
	var errs []error
	for i, name := range names {
		value, err := envfile.Get(name)
		values[i] = value
		errs = append(errs, err)
	}
	return values, errors.Join(errs...)
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
