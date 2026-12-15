package teardown

import (
	"context"
	"errors"

	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
	deploy "github.com/adrianozp/kalzone/app/services/deploy/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/approval"
)

type Deployments interface {
	Remove(ctx context.Context, a actor.Actor, serviceSlug, environment string) (deploy.Deployment, error)
	Freeze(ctx context.Context, serviceID string) error
	Teardown(ctx context.Context, serviceID string) (map[string]bool, error)
	Removing(ctx context.Context, serviceID, environment string) (bool, error)
}

type Workloads interface {
	Forget(ctx context.Context, serviceID string) error
}

type Host struct {
	Deployments
	workloads Workloads
}

func NewHost(d Deployments, w Workloads) Host {
	return Host{Deployments: d, workloads: w}
}

func (h Host) ForgetRuntime(ctx context.Context, serviceID string) error {
	return h.workloads.Forget(ctx, serviceID)
}

func (h Host) Remove(ctx context.Context, a actor.Actor, serviceSlug, environment string) (catalog.TeardownStep, error) {
	d, err := h.Deployments.Remove(ctx, a, serviceSlug, environment)
	var pending *approval.Pending
	if errors.As(err, &pending) {
		return catalog.TeardownStep{
			Environment: environment, Status: catalog.TeardownAwaitingApproval, RequestID: pending.ID, ApproveURL: pending.ApproveURL,
		}, nil
	}
	return catalog.TeardownStep{Environment: environment, Status: catalog.TeardownRemoving, DeploymentID: d.ID}, err
}
