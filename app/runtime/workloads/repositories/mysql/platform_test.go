package mysql_test

import (
	"testing"
	"time"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/runtime/workloads/repositories/mysql"
	"github.com/adrianozp/kalzone/internal/testdb"
	"github.com/stretchr/testify/require"
)

func controlplane(version string, at time.Time) workloads.PlatformComponent {
	return workloads.PlatformComponent{
		Name: "controlplane", Agent: "vps-1", ObservedAt: at,
		Live:      workloads.PlatformRelease{Version: version, Image: "img:" + version, Colour: "green", UpdatedAt: at.Add(-time.Hour)},
		Container: workloads.PlatformContainer{Found: true, Name: "controlplane-green", State: "running", Health: "healthy"},
		History: []workloads.PlatformDeploy{
			{At: at.Add(-time.Hour), Version: version, Outcome: workloads.OutcomeDeployed, Strategy: "bluegreen", Colour: "green"},
			{At: at.Add(-2 * time.Hour), Version: version, Outcome: workloads.OutcomeRolledBack, Step: "gate", Reason: "p95 too high"},
		},
	}
}

func Test_SavePlatformKeepsTheLatestReport(t *testing.T) {
	repo := mysql.NewWorkloadRepository(testdb.Open(t))
	at := time.Now().UTC().Truncate(time.Millisecond)

	require.NoError(t, repo.SavePlatform(ctx, controlplane("abc", at)))
	require.NoError(t, repo.SavePlatform(ctx, controlplane("def", at.Add(time.Minute))))
	got, found, err := repo.Platform(ctx, "controlplane")

	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "def", got.Live.Version)
	require.Equal(t, at.Add(time.Minute), got.ObservedAt)
	require.Len(t, got.History, 2)
	require.Equal(t, "p95 too high", got.History[1].Reason)
	require.Equal(t, "controlplane-green", got.Container.Name)
}

func Test_AnUnreportedPlatformComponentIsNotFound(t *testing.T) {
	repo := mysql.NewWorkloadRepository(testdb.Open(t))

	_, found, err := repo.Platform(ctx, "controlplane")

	require.NoError(t, err)
	require.False(t, found)
}
