package runtime

import (
	"context"
	"time"

	"github.com/adrianozp/kalzone/app/iam/authz"
	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/services/deploy/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/events"
)

type Operations interface {
	CreateOperation(ctx context.Context, o workloads.Operation) error
	ActiveResizes(ctx context.Context) ([]workloads.Operation, error)
	GetOperation(ctx context.Context, id string) (workloads.Operation, error)
	TransitionOperation(ctx context.Context, o workloads.Operation, from workloads.OperationStatus) error
	ExpirePendingOperations(ctx context.Context, before time.Time) (int, error)
	ExpireInProgressOperations(ctx context.Context, before time.Time) (int, error)
	OldestPendingOperation(ctx context.Context) (workloads.Operation, bool, error)
}

type Deployments interface {
	Active(ctx context.Context, serviceID, environment string) ([]entities.Deployment, error)
	LatestSucceeded(ctx context.Context, serviceID, environment string) (entities.Deployment, bool, error)
	AllLive(ctx context.Context) ([]entities.Deployment, error)
}

type Specs interface {
	CurrentSpec(ctx context.Context, serviceSlug, environment string) (entities.RuntimeSpec, error)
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
