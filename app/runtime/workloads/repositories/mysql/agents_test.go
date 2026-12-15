package mysql_test

import (
	"context"
	"testing"
	"time"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/runtime/workloads/repositories/mysql"
	"github.com/adrianozp/kalzone/internal/testdb"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

func Test_TouchAgentUpserts(t *testing.T) {
	repo := mysql.NewWorkloadRepository(testdb.Open(t))
	require.NoError(t, repo.TouchAgent(ctx, workloads.Agent{Name: "vps-1", Version: "a", LastSeenAt: time.Now().UTC()}))
	require.NoError(t, repo.TouchAgent(ctx, workloads.Agent{Name: "vps-1", Version: "b", LastSeenAt: time.Now().UTC()}))

	agents, err := repo.Agents(ctx)

	require.NoError(t, err)
	require.Len(t, agents, 1)
	require.Equal(t, "b", agents[0].Version)
}
