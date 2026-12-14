package remediator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	Finished    = "finished"
	Failed      = "failed"
	Unavailable = "unavailable"
)

type Outcome struct {
	Status string
	Text   string
}

type Runner struct {
	cfg        RunConfig
	kalzoneURL string
	token      string
}

type result struct {
	Subtype        string `json:"subtype"`
	IsError        bool   `json:"is_error"`
	Result         string `json:"result"`
	APIErrorStatus int    `json:"api_error_status"`
}

var unavailableStatuses = map[int]bool{401: true, 403: true, 429: true, 529: true}

var unavailableTexts = []string{"not logged in", "usage limit", "rate limit", "credit balance", "authenticate"}

func NewRunner(cfg RunConfig, kalzoneURL, token string) Runner {
	return Runner{cfg: cfg, kalzoneURL: kalzoneURL, token: token}
}

func (r Runner) Run(ctx context.Context, g Group) Outcome {
	dir, err := os.MkdirTemp("", "remediation-")
	if err != nil {
		return Outcome{Status: Failed, Text: err.Error()}
	}
	defer os.RemoveAll(dir)
	prompt, mcp, err := r.prepare(dir, g)
	if err != nil {
		return Outcome{Status: Failed, Text: err.Error()}
	}
	ctx, cancel := context.WithTimeout(ctx, r.cfg.Timeout)
	defer cancel()
	out, err := r.exec(ctx, dir, prompt, mcp)
	return classify(ctx, out, err)
}

func (r Runner) prepare(dir string, g Group) (string, string, error) {
	prompt, err := Prompt(g)
	if err != nil {
		return "", "", err
	}
	mcp, err := writeMCPConfig(dir, r.kalzoneURL, r.token)
	return prompt, mcp, err
}

func (r Runner) exec(ctx context.Context, dir, prompt, mcp string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, r.cfg.Claude, r.Args(mcp)...)
	cmd.Dir = dir
	cmd.Env = r.Env(dir)
	cmd.Stdin = strings.NewReader(prompt)
	cmd.WaitDelay = 5 * time.Second
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	err := cmd.Run()
	return stdout.Bytes(), err
}

func (r Runner) Args(mcp string) []string {
	return []string{
		"-p", "--output-format", "json", "--model", r.cfg.Model, "--max-turns", strconv.Itoa(r.cfg.MaxTurns),
		"--permission-mode", "dontAsk", "--no-session-persistence", "--tools", "",
		"--strict-mcp-config", "--mcp-config", mcp, "--allowedTools", strings.Join(AllowedTools(), ","),
	}
}

func (r Runner) Env(home string) []string {
	base := []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1"}
	return append(base, r.cfg.Credentials...)
}

func classify(ctx context.Context, out []byte, runErr error) Outcome {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Outcome{Status: Failed, Text: "the run timed out"}
	}
	if ctx.Err() != nil {
		return Outcome{Status: Failed, Text: "the run was stopped"}
	}
	var res result
	if err := json.Unmarshal(out, &res); err != nil {
		return notStarted(out, runErr)
	}
	return judge(res)
}

func judge(res result) Outcome {
	switch {
	case res.IsError && unavailable(res):
		return Outcome{Status: Unavailable, Text: res.Result}
	case res.IsError || res.Subtype != "success":
		return Outcome{Status: Failed, Text: strings.TrimSpace("the agent stopped (" + res.Subtype + ") " + res.Result)}
	}
	return Outcome{Status: Finished, Text: res.Result}
}

func unavailable(res result) bool {
	if unavailableStatuses[res.APIErrorStatus] {
		return true
	}
	text := strings.ToLower(res.Result)
	for _, marker := range unavailableTexts {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

func notStarted(out []byte, runErr error) Outcome {
	var exitErr *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exitErr) {
		return Outcome{Status: Unavailable, Text: fmt.Sprintf("the agent could not start: %v", runErr)}
	}
	return Outcome{Status: Failed, Text: fmt.Sprintf("the agent answered no result (%v): %s", runErr, tail(out, 2000))}
}

func tail(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[len(b)-n:])
}
