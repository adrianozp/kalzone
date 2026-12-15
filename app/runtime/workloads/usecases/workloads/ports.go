package workloads

import (
	"context"
	"time"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/events"
)

type Operations interface {
	CreateOperation(ctx context.Context, o entities.Operation) error
	ActiveResizes(ctx context.Context) ([]entities.Operation, error)
	GetOperation(ctx context.Context, id string) (entities.Operation, error)
	TransitionOperation(ctx context.Context, o entities.Operation, from entities.OperationStatus) error
	ExpirePendingOperations(ctx context.Context, before time.Time) (int, error)
	ExpireInProgressOperations(ctx context.Context, before time.Time) (int, error)
	OldestPendingOperation(ctx context.Context) (entities.Operation, bool, error)
}

type Deployments interface {
	Live(ctx context.Context, serviceID, environment string) (entities.LiveDeployment, bool, error)
	Deploying(ctx context.Context, serviceID, environment string) (bool, error)
	AllLive(ctx context.Context) ([]entities.LiveDeployment, error)
}

type Specs interface {
	CurrentSpec(ctx context.Context, serviceSlug, environment string) (entities.Spec, error)
	ReviseResources(ctx context.Context, a actor.Actor, serviceSlug, environment string, cpuMillis, memoryMB *int) error
}

type Authorizer interface {
	Gate(ctx context.Context, a actor.Actor, action authz.Action, r authz.Resource) (authz.Gate, error)
}

type Publisher interface {
	Publish(ctx context.Context, event events.Event)
}

type Authors interface {
	LoginOf(ctx context.Context, userID string) (string, error)
}
