package agents_test

import (
	"context"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/runtime/workloads/usecases/agents"
	"github.com/adrianozp/kalzone/app/runtime/workloads/usecases/fakestore"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

func setup() (*fakestore.Store, agents.AgentsUsecase) {
	store := fakestore.New()
	return store, agents.NewAgentsUsecase(store, fakestore.Services{})
}

func Test_Heartbeat_TouchesTheAgent(t *testing.T) {
	store, usecase := setup()

	require.NoError(t, usecase.Heartbeat(ctx, "vps-1", "1.2.3"))

	seen := store.Seen["vps-1"]
	require.Equal(t, "1.2.3", seen.Version)
	require.WithinDuration(t, time.Now(), seen.LastSeenAt, time.Minute)
}

func Test_Agents_ListsWhatWasSeen(t *testing.T) {
	store, usecase := setup()
	store.Seen["vps-2"] = entities.Agent{Name: "vps-2"}
	store.Seen["vps-1"] = entities.Agent{Name: "vps-1"}

	agents, err := usecase.Agents(ctx)

	require.NoError(t, err)
	require.Equal(t, []entities.Agent{{Name: "vps-1"}, {Name: "vps-2"}}, agents)
}

func Test_Forget_DeletesTheServiceStatuses(t *testing.T) {
	store, usecase := setup()
	require.NoError(t, store.SaveRuntime(ctx, []entities.RuntimeStatus{{ServiceID: "s3", Environment: "dev"}, {ServiceID: "s4", Environment: "dev"}}))

	require.NoError(t, usecase.Forget(ctx, "s3"))

	require.Len(t, store.Runtimes, 1)
	require.Contains(t, store.Runtimes, "s4/dev")
}
