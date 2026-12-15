package mysql_test

import (
	"testing"
	"time"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/runtime/workloads/repositories/mysql"
	"github.com/adrianozp/kalzone/internal/testdb"
	"github.com/stretchr/testify/require"
)

func status(env, state string, at time.Time) workloads.RuntimeStatus {
	started := at.Add(-time.Hour)
	return workloads.RuntimeStatus{
		ServiceID: "s", Environment: env, Container: "api-" + env + "-blue", Found: true, State: state, Health: "healthy",
		HealthLog: []string{"ok"}, Restarts: 1, Image: "img@sha256:x", MemoryLimitMB: 128, CPULimitMillis: 250,
		StartedAt: &started, ObservedAt: at, Agent: "vps-1",
	}
}

func Test_SaveRuntimeKeepsOneRowPerServiceAndEnvironment(t *testing.T) {
	repo := mysql.NewWorkloadRepository(testdb.Open(t))
	at := time.Now().UTC().Truncate(time.Millisecond)

	require.NoError(t, repo.SaveRuntime(ctx, []workloads.RuntimeStatus{status("dev", "running", at), status("prod", "running", at)}))
	require.NoError(t, repo.SaveRuntime(ctx, []workloads.RuntimeStatus{status("dev", "exited", at.Add(time.Second))}))
	dev, found, err := repo.Runtime(ctx, "s", "dev")

	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "exited", dev.State)
	require.Equal(t, []string{"ok"}, dev.HealthLog)
	require.Equal(t, at.Add(time.Second), dev.ObservedAt)
	require.Equal(t, 128, dev.MemoryLimitMB)
}

func Test_RuntimeOfAnUnreportedServiceIsNotFound(t *testing.T) {
	repo := mysql.NewWorkloadRepository(testdb.Open(t))

	_, found, err := repo.Runtime(ctx, "s", "dev")

	require.NoError(t, err)
	require.False(t, found)
}

func Test_DeleteStatusesForgetsEveryEnvironmentOfTheService(t *testing.T) {
	repo := mysql.NewWorkloadRepository(testdb.Open(t))
	at := time.Now().UTC().Truncate(time.Millisecond)
	require.NoError(t, repo.SaveRuntime(ctx, []workloads.RuntimeStatus{status("dev", "running", at), status("prod", "running", at)}))

	require.NoError(t, repo.DeleteStatuses(ctx, "s"))
	_, devFound, _ := repo.Runtime(ctx, "s", "dev")
	_, prodFound, _ := repo.Runtime(ctx, "s", "prod")

	require.False(t, devFound)
	require.False(t, prodFound)
}
