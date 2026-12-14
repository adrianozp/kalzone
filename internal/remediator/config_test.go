package remediator_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/internal/remediator"
	"github.com/stretchr/testify/require"
)

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("REMEDIATOR_SECRET", "s3cret")
	t.Setenv("REMEDIATOR_KALZONE_URL", "http://controlplane:8080")
	t.Setenv("REMEDIATOR_KALZONE_TOKEN", "kz_remediator")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "")
	t.Setenv("ANTHROPIC_API_KEY", "")
}

func Test_LoadConfig_Defaults(t *testing.T) {
	setRequired(t)

	cfg, err := remediator.LoadConfig()

	require.NoError(t, err)
	require.Equal(t, ":8080", cfg.Addr)
	require.Equal(t, remediator.RunConfig{Claude: "claude", Model: "sonnet", MaxTurns: 60, Timeout: 15 * time.Minute}, cfg.Run)
}

func Test_LoadConfig_PassesWhicheverClaudeCredentialIsSet(t *testing.T) {
	setRequired(t)
	path := filepath.Join(t.TempDir(), "oauth")
	require.NoError(t, os.WriteFile(path, []byte("oat-from-file\n"), 0o600))
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN_FILE", path)
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-key")

	cfg, err := remediator.LoadConfig()

	require.NoError(t, err)
	require.Equal(t, []string{"CLAUDE_CODE_OAUTH_TOKEN=oat-from-file", "ANTHROPIC_API_KEY=sk-ant-key"}, cfg.Run.Credentials)
}

func Test_LoadConfig_NeedsTheSecretTheURLAndTheToken(t *testing.T) {
	setRequired(t)
	t.Setenv("REMEDIATOR_KALZONE_TOKEN", "")

	_, err := remediator.LoadConfig()

	require.ErrorContains(t, err, "REMEDIATOR_KALZONE_TOKEN")
}

func Test_LoadConfig_RefusesABadTimeout(t *testing.T) {
	setRequired(t)
	t.Setenv("REMEDIATOR_RUN_TIMEOUT", "soon")

	_, err := remediator.LoadConfig()

	require.Error(t, err)
}
