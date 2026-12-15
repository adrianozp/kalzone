package execution_test

import (
	"strings"
	"testing"

	"github.com/adrianozp/kalzone/app/services/deploy/entities"
	"github.com/stretchr/testify/require"
)

func Test_Finish_KeepsTheFailureClipped(t *testing.T) {
	store, _, usecase := setup(false)
	d := pending(store, "d1", "dev", entities.StatusPending)
	d.Status, d.Agent = entities.StatusInProgress, "vps-1"
	store.ByID["d1"] = d
	logs := make([]string, 70)
	for i := range logs {
		logs[i] = strings.Repeat("l", 3000)
	}

	_, err := usecase.Finish(ctx, "vps-1", "d1", false, "deployctl: exit status 10", &entities.Failure{Class: entities.FailureUnhealthy, Logs: logs})

	require.NoError(t, err)
	stored := store.ByID["d1"].Failure
	require.Equal(t, entities.FailureUnhealthy, stored.Class)
	require.Len(t, stored.Logs, 50)
	require.Len(t, stored.Logs[0], 2000)
}

func Test_Finish_DropsAFailureOnSuccess(t *testing.T) {
	store, _, usecase := setup(false)
	d := pending(store, "d1", "dev", entities.StatusPending)
	d.Status, d.Agent = entities.StatusInProgress, "vps-1"
	store.ByID["d1"] = d

	_, err := usecase.Finish(ctx, "vps-1", "d1", true, "live", &entities.Failure{Class: entities.FailureCrashed})

	require.NoError(t, err)
	require.Nil(t, store.ByID["d1"].Failure)
}
