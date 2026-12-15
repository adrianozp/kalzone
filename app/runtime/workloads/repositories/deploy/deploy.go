package deploy

import (
	"context"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	deployment "github.com/adrianozp/kalzone/app/services/deploy/entities"
)

type Store interface {
	LatestSucceeded(ctx context.Context, serviceID, environment string) (deployment.Deployment, bool, error)
	Active(ctx context.Context, serviceID, environment string) ([]deployment.Deployment, error)
	AllLive(ctx context.Context) ([]deployment.Deployment, error)
}

type Running struct {
	store Store
}

func NewRunning(store Store) Running {
	return Running{store: store}
}

func (r Running) Live(ctx context.Context, serviceID, environment string) (entities.LiveDeployment, bool, error) {
	d, found, err := r.store.LatestSucceeded(ctx, serviceID, environment)
	return liveOf(d), found, err
}

func (r Running) Deploying(ctx context.Context, serviceID, environment string) (bool, error) {
	active, err := r.store.Active(ctx, serviceID, environment)
	return len(active) > 0, err
}

func (r Running) AllLive(ctx context.Context) ([]entities.LiveDeployment, error) {
	ds, err := r.store.AllLive(ctx)
	if err != nil {
		return nil, err
	}
	live := make([]entities.LiveDeployment, 0, len(ds))
	for _, d := range ds {
		live = append(live, liveOf(d))
	}
	return live, nil
}

func liveOf(d deployment.Deployment) entities.LiveDeployment {
	return entities.LiveDeployment{ServiceID: d.ServiceID, Environment: d.Environment, Removal: d.Strategy == deployment.StrategyRemove}
}
