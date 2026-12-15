package teardown_test

import (
	"context"
	"testing"

	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/adrianozp/kalzone/app/services/catalog/repositories/teardown"
	deploy "github.com/adrianozp/kalzone/app/services/deploy/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/approval"
	"github.com/stretchr/testify/require"
)

type deployments struct{ pending bool }

func (d deployments) Remove(context.Context, actor.Actor, string, string) (deploy.Deployment, error) {
	if d.pending {
		return deploy.Deployment{}, &approval.Pending{ID: "c1", ApproveURL: "https://platform/requests/c1"}
	}
	return deploy.Deployment{ID: "rm1"}, nil
}

func (deployments) Freeze(context.Context, string) error                      { return nil }
func (deployments) Teardown(context.Context, string) (map[string]bool, error) { return nil, nil }
func (deployments) Removing(context.Context, string, string) (bool, error)    { return false, nil }

type workloads struct{ forgotten *[]string }

func (w workloads) Forget(_ context.Context, serviceID string) error {
	*w.forgotten = append(*w.forgotten, serviceID)
	return nil
}

func Test_Remove_NamesTheRemovalOrTheRequestThatWaitsForApproval(t *testing.T) {
	scheduled, err := teardown.NewHost(deployments{}, workloads{&[]string{}}).Remove(context.Background(), actor.Actor{}, "api", "dev")
	require.NoError(t, err)
	gated, err := teardown.NewHost(deployments{pending: true}, workloads{&[]string{}}).Remove(context.Background(), actor.Actor{}, "api", "prod")
	require.NoError(t, err)

	require.Equal(t, catalog.TeardownStep{Environment: "dev", Status: catalog.TeardownRemoving, DeploymentID: "rm1"}, scheduled)
	require.Equal(t, catalog.TeardownStep{
		Environment: "prod", Status: catalog.TeardownAwaitingApproval, RequestID: "c1", ApproveURL: "https://platform/requests/c1",
	}, gated)
}

func Test_ForgetRuntime_AsksTheWorkloads(t *testing.T) {
	forgotten := []string{}

	require.NoError(t, teardown.NewHost(deployments{}, workloads{&forgotten}).ForgetRuntime(context.Background(), "s3"))

	require.Equal(t, []string{"s3"}, forgotten)
}
