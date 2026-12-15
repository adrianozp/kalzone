package runtime

import (
	"context"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/services/deploy/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/clock"
	"github.com/adrianozp/kalzone/pkg/config"
)

var (
	errServiceRequired     = apperror.Invalid("service is required").WithField("service").WithHint("list services with GET /api/v1/services")
	errEnvironmentRequired = apperror.Invalid("env is required").WithField("env").WithHint("list environments with GET /api/v1/environments")
	errServiceNotVisible   = apperror.NotFound("service not found").WithHint("list services with GET /api/v1/services")
	errNotReported         = apperror.NotFound("no runtime status yet").WithHint("the agent reports every 15s; deploy the service first")
)

type Store interface {
	Runtime(ctx context.Context, serviceID, environment string) (workloads.RuntimeStatus, bool, error)
}

type ServiceLookup interface {
	FindService(ctx context.Context, slug string) (entities.ServiceRef, error)
	FindServiceByID(ctx context.Context, id string) (entities.ServiceRef, error)
}

type Meter interface {
	Usage(ctx context.Context, container string) (cpuMillis, memoryMB int, ok bool)
}

type RuntimeUsecase struct {
	store       Store
	services    ServiceLookup
	meter       Meter
	operations  Operations
	deployments Deployments
	specs       Specs
	authz       Authorizer
	publisher   Publisher
	authors     Authors
	limits      Ceiling
}

func NewRuntimeUsecase(cfg config.Config, store Store, services ServiceLookup, meter Meter, operations Operations, deployments Deployments, specs Specs, authz Authorizer, publisher Publisher, authors Authors) RuntimeUsecase {
	return RuntimeUsecase{
		store: store, services: services, meter: meter, operations: operations, deployments: deployments, specs: specs,
		authz: authz, publisher: publisher, authors: authors,
		limits: Ceiling{MemoryBudgetMB: cfg.Workload.MemoryBudgetMB, MaxCPUMillis: cfg.Workload.MaxCPUMillis},
	}
}

func (u RuntimeUsecase) StatusFor(ctx context.Context, a actor.Actor, serviceSlug, environment string) (workloads.RuntimeView, error) {
	service, err := u.visibleService(ctx, a, serviceSlug, environment)
	if err != nil {
		return workloads.RuntimeView{}, err
	}
	status, found, err := u.store.Runtime(ctx, service.ID, environment)
	if err != nil || !found {
		return workloads.RuntimeView{}, firstOr(err, errNotReported)
	}
	view := workloads.RuntimeView{Service: service.Slug, Environment: environment, Status: status, Stale: status.Stale(clock.Now())}
	view.Usage = u.usage(ctx, status)
	return view, nil
}

func (u RuntimeUsecase) visibleService(ctx context.Context, a actor.Actor, serviceSlug, environment string) (entities.ServiceRef, error) {
	switch {
	case serviceSlug == "":
		return entities.ServiceRef{}, errServiceRequired
	case environment == "":
		return entities.ServiceRef{}, errEnvironmentRequired
	}
	service, err := u.services.FindService(ctx, serviceSlug)
	if err == nil && !a.Sees(service.ID) {
		return entities.ServiceRef{}, errServiceNotVisible
	}
	return service, err
}

func (u RuntimeUsecase) usage(ctx context.Context, status workloads.RuntimeStatus) *workloads.Usage {
	if !status.Found || status.Container == "" {
		return nil
	}
	cpu, memory, ok := u.meter.Usage(ctx, status.Container)
	if !ok {
		return nil
	}
	return &workloads.Usage{CPUMillis: cpu, CPULimitMillis: status.CPULimitMillis, MemoryMB: memory, MemoryLimitMB: status.MemoryLimitMB}
}

func firstOr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}
