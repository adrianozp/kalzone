package agents_test

import (
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/stretchr/testify/require"
)

func Test_ReportStatus_StoresKnownWorkloadsAndSkipsUnknownOnes(t *testing.T) {
	store, usecase := setup()
	at := time.Now().UTC()
	snapshots := []entities.Snapshot{
		{Service: "api", Environment: "dev", Status: entities.RuntimeStatus{Container: "api-dev-blue", Found: true, State: "running"}},
		{Service: "gone", Environment: "dev", Status: entities.RuntimeStatus{Found: false}},
	}

	require.NoError(t, usecase.ReportStatus(ctx, "vps-1", at, snapshots))

	stored := store.Runtimes["s1/dev"]
	require.Len(t, store.Runtimes, 1)
	require.Equal(t, "running", stored.State)
	require.Equal(t, "vps-1", stored.Agent)
	require.Equal(t, "s1", stored.ServiceID)
	require.Equal(t, at, stored.ObservedAt)
}
