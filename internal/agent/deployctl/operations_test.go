package deployctl_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrianozp/kalzone/internal/agent/deployctl"
	"github.com/adrianozp/kalzone/pkg/agentapi"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

const recordingDocker = `#!/bin/sh
echo "$@" > "$(dirname "$0")/docker-args"
if [ -f "$(dirname "$0")/docker-fails" ]; then
  echo "Error response from daemon: no such container" >&2
  exit 1
fi
`

func operable(t *testing.T) (deployctl.Runtime, string) {
	t.Helper()
	root, bin := t.TempDir(), t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "docker"), []byte(recordingDocker), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "state"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(root, "state", "api-dev.json"), []byte(`{"colour":"green","image":"img@1"}`), 0o644))
	return deployctl.Runtime{Root: root, Docker: filepath.Join(bin, "docker")}, bin
}

func intp(v int) *int { return &v }

func Test_Run_Restart(t *testing.T) {
	runtime, bin := operable(t)

	err := runtime.Run(ctx, agentapi.Operation{ID: "o1", Workload: "api-dev", Kind: "restart"})

	require.NoError(t, err)
	require.Equal(t, "restart api-dev-green\n", read(t, filepath.Join(bin, "docker-args")))
}

func Test_Run_ResizeArguments(t *testing.T) {
	cases := map[string]struct {
		cpu, memory *int
		want        string
	}{
		"cpu only":    {cpu: intp(750), want: "update --cpus 0.75 api-dev-green\n"},
		"memory only": {memory: intp(384), want: "update --memory 384m --memory-swap 384m api-dev-green\n"},
		"both":        {cpu: intp(1500), memory: intp(512), want: "update --cpus 1.5 --memory 512m --memory-swap 512m api-dev-green\n"},
		"no cpu cap":  {cpu: intp(0), want: "update --cpus 0 api-dev-green\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			runtime, bin := operable(t)

			err := runtime.Run(ctx, agentapi.Operation{ID: "o1", Workload: "api-dev", Kind: "resize", CPUMillis: c.cpu, MemoryMB: c.memory})

			require.NoError(t, err)
			require.Equal(t, c.want, read(t, filepath.Join(bin, "docker-args")))
		})
	}
}

func Test_Run_NoStateFile_NoLiveContainer(t *testing.T) {
	runtime, bin := operable(t)

	err := runtime.Run(ctx, agentapi.Operation{ID: "o1", Workload: "ghost-dev", Kind: "restart"})

	require.EqualError(t, err, "no live container for ghost-dev")
	require.NoFileExists(t, filepath.Join(bin, "docker-args"))
}

func Test_Run_DockerFailure_CarriesItsStderr(t *testing.T) {
	runtime, bin := operable(t)
	require.NoError(t, os.WriteFile(filepath.Join(bin, "docker-fails"), nil, 0o644))

	err := runtime.Run(ctx, agentapi.Operation{ID: "o1", Workload: "api-dev", Kind: "restart"})

	require.EqualError(t, err, "docker restart: Error response from daemon: no such container")
}

func Test_Run_UnknownKind(t *testing.T) {
	runtime, _ := operable(t)

	err := runtime.Run(ctx, agentapi.Operation{ID: "o1", Workload: "api-dev", Kind: "reboot"})

	require.EqualError(t, err, `unknown operation kind "reboot"`)
}
