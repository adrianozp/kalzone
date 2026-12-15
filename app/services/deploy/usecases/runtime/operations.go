package runtime

import (
	"context"
	"time"

	"github.com/adrianozp/kalzone/app/iam/authz"
	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/services/deploy/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/clock"
	"github.com/adrianozp/kalzone/pkg/events"
	"github.com/adrianozp/kalzone/pkg/uuid"
)

const (
	pendingTimeout    = 5 * time.Minute
	inProgressTimeout = 10 * time.Minute
	claimAttempts     = 3
)

var (
	errDecommissioning = apperror.Conflict("this service is being deleted")
	errNotLive         = apperror.Conflict("nothing is running here").WithHint("deploy the service to this environment first")
	errDeploying       = apperror.Conflict("a deployment is in progress here, wait for it to finish").
				WithHint("follow it with GET /api/v1/deployments?service=<slug>&env=<env>, then try again")
	errNothingToResize = apperror.Invalid("give cpu_millis, memory_mb or both").WithField("cpu_millis").
				WithHint("send {\"cpu_millis\": 500}, {\"memory_mb\": 512} or both")
	errFinished   = apperror.Conflict("the operation already finished")
	errNotClaimed = apperror.Conflict("the operation was not claimed yet")
	errNotYours   = apperror.Forbidden("this operation is not running on this agent")
)

type ResizeRequest struct{ CPUMillis, MemoryMB *int }

type target struct {
	actor   actor.Actor
	action  authz.Action
	gate    authz.Gate
	service entities.ServiceRef
	env     string
}

func (t target) resource() authz.Resource {
	return authz.Resource{ServiceID: t.service.ID, Environment: t.env}
}

func (u RuntimeUsecase) Restart(ctx context.Context, a actor.Actor, serviceSlug, environment string) (workloads.Operation, error) {
	t, err := u.admit(ctx, a, authz.RestartWorkload, serviceSlug, environment)
	if err != nil {
		return workloads.Operation{}, err
	}
	return u.submit(ctx, t, newOperation(t, workloads.OperationRestart, ResizeRequest{}))
}

func (u RuntimeUsecase) Resize(ctx context.Context, a actor.Actor, serviceSlug, environment string, r ResizeRequest) (workloads.Operation, error) {
	if r.CPUMillis == nil && r.MemoryMB == nil {
		return workloads.Operation{}, errNothingToResize
	}
	t, err := u.admit(ctx, a, authz.ResizeWorkload, serviceSlug, environment)
	if err != nil {
		return workloads.Operation{}, err
	}
	if err := u.withinCeiling(ctx, t, r); err != nil {
		return workloads.Operation{}, err
	}
	return u.submit(ctx, t, newOperation(t, workloads.OperationResize, r))
}

func (u RuntimeUsecase) Operation(ctx context.Context, a actor.Actor, id string) (workloads.Operation, error) {
	op, err := u.operations.GetOperation(ctx, id)
	if err != nil {
		return workloads.Operation{}, err
	}
	service, err := u.services.FindServiceByID(ctx, op.ServiceID)
	if err != nil {
		return workloads.Operation{}, err
	}
	if !a.Sees(service.ID) {
		return workloads.Operation{}, apperror.NotFound("operation not found")
	}
	op.Service = service.Slug
	return op, nil
}

func (u RuntimeUsecase) admit(ctx context.Context, a actor.Actor, action authz.Action, serviceSlug, environment string) (target, error) {
	service, err := u.services.FindService(ctx, serviceSlug)
	if err != nil {
		return target{}, err
	}
	t := target{actor: a, action: action, service: service, env: environment}
	if t.gate, err = authz.Direct(u.authz.Gate(ctx, a, action, t.resource())); err != nil {
		return target{}, err
	}
	if err := refuseUnrunnable(service); err != nil {
		return target{}, err
	}
	return t, u.requireIdleLive(ctx, service.ID, environment)
}

func refuseUnrunnable(service entities.ServiceRef) error {
	if service.Decommissioning {
		return errDecommissioning
	}
	return nil
}

func (u RuntimeUsecase) requireIdleLive(ctx context.Context, serviceID, environment string) error {
	live, found, err := u.deployments.LatestSucceeded(ctx, serviceID, environment)
	if err != nil || !found || live.Strategy == entities.StrategyRemove {
		return firstOr(err, errNotLive)
	}
	active, err := u.deployments.Active(ctx, serviceID, environment)
	if err != nil || len(active) > 0 {
		return firstOr(err, errDeploying)
	}
	return nil
}

func (u RuntimeUsecase) withinCeiling(ctx context.Context, t target, r ResizeRequest) error {
	current, err := u.specs.CurrentSpec(ctx, t.service.Slug, t.env)
	if err != nil {
		return err
	}
	used, err := u.usedBudget(ctx, entities.WorkloadName(t.service.Slug, t.env))
	if err != nil {
		return err
	}
	return checkCeiling(current, resized(current, r), used, u.limits)
}

func resized(current entities.RuntimeSpec, r ResizeRequest) entities.RuntimeSpec {
	if r.CPUMillis != nil {
		current.CPUMillis = *r.CPUMillis
	}
	if r.MemoryMB != nil {
		current.MemoryMB = *r.MemoryMB
	}
	return current
}

func newOperation(t target, kind workloads.OperationKind, r ResizeRequest) workloads.Operation {
	return workloads.Operation{
		ID: uuid.NewUUID(), ServiceID: t.service.ID, Service: t.service.Slug, Environment: t.env, Workload: entities.WorkloadName(t.service.Slug, t.env),
		Kind: kind, CPUMillis: r.CPUMillis, MemoryMB: r.MemoryMB, Status: workloads.OperationPending,
		ActorID: t.actor.UserID, TokenID: t.actor.Token.ID, CreatedAt: clock.Now().UTC(),
	}
}

func (u RuntimeUsecase) submit(ctx context.Context, t target, op workloads.Operation) (workloads.Operation, error) {
	if err := u.operations.CreateOperation(ctx, op); err != nil {
		return workloads.Operation{}, err
	}
	u.publisher.Publish(ctx, operationEvent(t, op))
	authz.PublishBypass(ctx, u.publisher, t.gate, t.actor, t.action, t.resource())
	return op, nil
}

func operationEvent(t target, op workloads.Operation) events.Event {
	a := t.actor
	return events.Event{
		ActorID: a.UserID, ActorLogin: a.Login, TokenID: a.Token.ID, TokenName: a.Token.Name, Action: string(t.action),
		TargetKind: events.TargetService, TargetID: t.service.ID, TargetName: t.service.Slug, ServiceID: t.service.ID, Environment: t.env,
		Details: events.WithApproval(a, map[string]any{"operation": op.ID, "workload": op.Workload, "cpu_millis": op.CPUMillis, "memory_mb": op.MemoryMB}),
	}
}

func (u RuntimeUsecase) Sweep(ctx context.Context) (int, error) {
	pending, err := u.operations.ExpirePendingOperations(ctx, clock.Now().Add(-pendingTimeout))
	if err != nil {
		return pending, err
	}
	silent, err := u.operations.ExpireInProgressOperations(ctx, clock.Now().Add(-inProgressTimeout))
	return pending + silent, err
}
