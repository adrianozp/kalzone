package remediator_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/internal/remediator"
	"github.com/stretchr/testify/require"
)

type fakeClaude struct {
	dir  string
	path string
}

func newFakeClaude(t *testing.T, body string) fakeClaude {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "claude")
	record := "printf '%s\\n' \"$@\" > " + dir + "/args\ncat > " + dir + "/stdin\nenv > " + dir + "/env\ncp mcp.json " + dir + "/mcp.json\n"
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+record+body+"\n"), 0o755))
	return fakeClaude{dir: dir, path: path}
}

func (f fakeClaude) read(t *testing.T, name string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(f.dir, name))
	require.NoError(t, err)
	return string(body)
}

func runner(path string, timeout time.Duration) remediator.Runner {
	cfg := remediator.RunConfig{
		Claude: path, Model: "sonnet", MaxTurns: 60, Timeout: timeout,
		Credentials: []string{"CLAUDE_CODE_OAUTH_TOKEN=oat-test"},
	}
	return remediator.NewRunner(cfg, "http://controlplane:8080/", "kz_remediator")
}

func run(t *testing.T, body string) (remediator.Outcome, fakeClaude) {
	t.Helper()
	fake := newFakeClaude(t, body)
	return runner(fake.path, 5*time.Second).Run(context.Background(), group("g")), fake
}

func Test_Run_GivesTheAgentOnlyKalzoneTools(t *testing.T) {
	_, fake := run(t, `echo '{"type":"result","subtype":"success","is_error":false,"result":"fixed"}'`)
	args := strings.Split(strings.TrimSuffix(fake.read(t, "args"), "\n"), "\n")

	require.Equal(t, []string{
		"-p", "--output-format", "json", "--model", "sonnet", "--max-turns", "60",
		"--permission-mode", "dontAsk", "--no-session-persistence", "--tools", "",
		"--strict-mcp-config", "--mcp-config", args[14], "--allowedTools", strings.Join(remediator.AllowedTools(), ","),
	}, args)
	for _, tool := range remediator.AllowedTools() {
		require.True(t, strings.HasPrefix(tool, "mcp__kalzone__"), tool)
	}
}

func Test_Run_PointsTheMCPAtKalzoneWithTheRemediatorToken(t *testing.T) {
	_, fake := run(t, `echo '{"subtype":"success","result":"ok"}'`)
	var cfg struct {
		Servers map[string]struct {
			Type    string            `json:"type"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}

	require.NoError(t, json.Unmarshal([]byte(fake.read(t, "mcp.json")), &cfg))
	require.Equal(t, "http", cfg.Servers["kalzone"].Type)
	require.Equal(t, "http://controlplane:8080/mcp", cfg.Servers["kalzone"].URL)
	require.Equal(t, "Bearer kz_remediator", cfg.Servers["kalzone"].Headers["Authorization"])
}

func Test_Run_SendsThePromptOnStdinAndOnlyTheClaudeCredentialInTheEnvironment(t *testing.T) {
	_, fake := run(t, `echo '{"subtype":"success","result":"ok"}'`)
	env := fake.read(t, "env")

	require.Contains(t, fake.read(t, "stdin"), `Alert "Down" fired on service shop in environment prod`)
	require.Contains(t, env, "CLAUDE_CODE_OAUTH_TOKEN=oat-test")
	require.Contains(t, env, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1")
	require.Contains(t, env, "HOME=")
	require.NotContains(t, env, "kz_remediator")
}

func Test_Run_ReadsTheAgentsLastReply(t *testing.T) {
	outcome, _ := run(t, `echo '{"type":"result","subtype":"success","is_error":false,"result":"fixed: astronomy-db was starved"}'`)

	require.Equal(t, remediator.Outcome{Status: remediator.Finished, Text: "fixed: astronomy-db was starved"}, outcome)
}

func Test_Run_IsUnavailableWhenClaudeRefusesTheCredential(t *testing.T) {
	outcome, _ := run(t, `echo '{"subtype":"success","is_error":true,"api_error_status":401,"result":"Failed to authenticate. API Error: 401"}'; exit 1`)

	require.Equal(t, remediator.Unavailable, outcome.Status)
	require.Contains(t, outcome.Text, "Failed to authenticate")
}

func Test_Run_IsUnavailableWithoutACredentialOrOverItsLimit(t *testing.T) {
	notLoggedIn, _ := run(t, `echo '{"subtype":"success","is_error":true,"result":"Not logged in · Please run /login"}'; exit 1`)
	limited, _ := run(t, `echo '{"subtype":"success","is_error":true,"result":"Claude AI usage limit reached"}'; exit 1`)

	require.Equal(t, remediator.Unavailable, notLoggedIn.Status)
	require.Equal(t, remediator.Unavailable, limited.Status)
}

func Test_Run_IsUnavailableWhenClaudeIsMissing(t *testing.T) {
	outcome := runner(filepath.Join(t.TempDir(), "missing"), time.Second).Run(context.Background(), group("g"))

	require.Equal(t, remediator.Unavailable, outcome.Status)
	require.Contains(t, outcome.Text, "could not start")
}

func Test_Run_FailsWhenTheAgentRunsOutOfTurnsOrAnswersNothing(t *testing.T) {
	outOfTurns, _ := run(t, `echo '{"subtype":"error_max_turns","is_error":false,"result":""}'`)
	garbage, _ := run(t, `echo 'segfault'; exit 2`)

	require.Equal(t, remediator.Outcome{Status: remediator.Failed, Text: "the agent stopped (error_max_turns)"}, outOfTurns)
	require.Equal(t, remediator.Failed, garbage.Status)
	require.Contains(t, garbage.Text, "segfault")
}

func Test_Run_StopsTheAgentAtTheTimeout(t *testing.T) {
	fake := newFakeClaude(t, "exec sleep 10")
	started := time.Now()

	outcome := runner(fake.path, 200*time.Millisecond).Run(context.Background(), group("g"))

	require.Equal(t, remediator.Outcome{Status: remediator.Failed, Text: "the run timed out"}, outcome)
	require.Less(t, time.Since(started), 3*time.Second)
}

func Test_Run_LetsAToolCallOutlastTheLongestWait(t *testing.T) {
	_, fake := run(t, `echo '{"subtype":"success","result":"ok"}'`)
	var cfg struct {
		Servers map[string]struct {
			Timeout int64 `json:"timeout"`
		} `json:"mcpServers"`
	}

	require.NoError(t, json.Unmarshal([]byte(fake.read(t, "mcp.json")), &cfg))
	require.Greater(t, time.Duration(cfg.Servers["kalzone"].Timeout)*time.Millisecond, 120*time.Second)
}
