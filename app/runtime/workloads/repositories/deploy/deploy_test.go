package deploy_test

import (
	"context"
	"testing"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/runtime/workloads/repositories/deploy"
	deployment "github.com/adrianozp/kalzone/app/services/deploy/entities"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

type store struct {
	latest deployment.Deployment
	found  bool
	active []deployment.Deployment
	live   []deployment.Deployment
}

func (s store) LatestSucceeded(context.Context, string, string) (deployment.Deployment, bool, error) {
	return s.latest, s.found, nil
}

func (s store) Active(context.Context, string, string) ([]deployment.Deployment, error) {
	return s.active, nil
}

func (s store) AllLive(context.Context) ([]deployment.Deployment, error) {
	return s.live, nil
}

func Test_Live_MapsRemovalStrategy(t *testing.T) {
	running := deploy.NewRunning(store{found: true, latest: deployment.Deployment{ServiceID: "s1", Environment: "dev", Strategy: deployment.StrategyRemove}})
	live, found, err := running.Live(ctx, "s1", "dev")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, entities.LiveDeployment{ServiceID: "s1", Environment: "dev", Removal: true}, live)
}

func Test_Live_NotFound(t *testing.T) {
	_, found, err := deploy.NewRunning(store{}).Live(ctx, "s1", "dev")
	require.NoError(t, err)
	require.False(t, found)
}

func Test_Deploying_TrueWhenAnyActive(t *testing.T) {
	deploying, err := deploy.NewRunning(store{active: []deployment.Deployment{{ID: "d1"}}}).Deploying(ctx, "s1", "dev")
	require.NoError(t, err)
	require.True(t, deploying)
}

func Test_Deploying_FalseWhenIdle(t *testing.T) {
	deploying, err := deploy.NewRunning(store{}).Deploying(ctx, "s1", "dev")
	require.NoError(t, err)
	require.False(t, deploying)
}

func Test_AllLive_KeepsServiceAndEnvironment(t *testing.T) {
	running := deploy.NewRunning(store{live: []deployment.Deployment{
		{ServiceID: "s1", Environment: "dev", Strategy: deployment.StrategyBlueGreen},
		{ServiceID: "s2", Environment: "prod", Strategy: deployment.StrategyRemove},
	}})
	live, err := running.AllLive(ctx)
	require.NoError(t, err)
	require.Equal(t, []entities.LiveDeployment{
		{ServiceID: "s1", Environment: "dev"},
		{ServiceID: "s2", Environment: "prod", Removal: true},
	}, live)
}
