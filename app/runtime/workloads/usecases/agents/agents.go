package agents

import (
	"context"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/clock"
)

type Store interface {
	TouchAgent(ctx context.Context, a entities.Agent) error
	Agents(ctx context.Context) ([]entities.Agent, error)
	SaveRuntime(ctx context.Context, statuses []entities.RuntimeStatus) error
	DeleteStatuses(ctx context.Context, serviceID string) error
}

type ServiceLookup interface {
	FindService(ctx context.Context, slug string) (entities.ServiceRef, error)
}

type AgentsUsecase struct {
	store    Store
	services ServiceLookup
}

func NewAgentsUsecase(store Store, services ServiceLookup) AgentsUsecase {
	return AgentsUsecase{store: store, services: services}
}

func (u AgentsUsecase) Heartbeat(ctx context.Context, name, version string) error {
	return u.store.TouchAgent(ctx, entities.Agent{Name: name, Version: version, LastSeenAt: clock.Now().UTC()})
}

func (u AgentsUsecase) Agents(ctx context.Context) ([]entities.Agent, error) {
	return u.store.Agents(ctx)
}

func (u AgentsUsecase) Forget(ctx context.Context, serviceID string) error {
	return u.store.DeleteStatuses(ctx, serviceID)
}
