package queues

import (
	"context"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/resources/queue/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/approval"
	"github.com/adrianozp/kalzone/pkg/events"
)

type ServiceRef struct {
	ID   string
	Slug string
	Port int
}

type Store interface {
	Create(ctx context.Context, q entities.Queue, v entities.Version) error
	InsertVersion(ctx context.Context, q entities.Queue, v entities.Version) error
	SetPaused(ctx context.Context, queueID string, paused bool) error
	Get(ctx context.Context, environment, name string) (entities.Queue, error)
	List(ctx context.Context, environment string) ([]entities.Queue, error)
	Delete(ctx context.Context, queueID string, deletion entities.Command) error
	Versions(ctx context.Context, queueID string, before, limit int) ([]entities.Version, error)
	AddCommand(ctx context.Context, c entities.Command) error
	DeleteCredentials(ctx context.Context, serviceID string) error
}

type ServiceLookup interface {
	FindService(ctx context.Context, slug string) (ServiceRef, error)
	FindServiceByID(ctx context.Context, id string) (ServiceRef, error)
}

type EnvironmentLookup interface {
	EnvironmentExists(ctx context.Context, slug string) error
}

type StatsReader interface {
	Latest(queueID string) (entities.Stats, bool)
}

type Authorizer interface {
	Gate(ctx context.Context, a actor.Actor, action authz.Action, r authz.Resource) (authz.Gate, error)
}

type Requests interface {
	Submit(ctx context.Context, a actor.Actor, c approval.Change) (*approval.Pending, error)
}

type Publisher interface {
	Publish(ctx context.Context, event events.Event)
}

type QueuesUsecase struct {
	store        Store
	services     ServiceLookup
	environments EnvironmentLookup
	stats        StatsReader
	authz        Authorizer
	publisher    Publisher
	requests     Requests
}

func NewQueuesUsecase(store Store, services ServiceLookup, environments EnvironmentLookup, stats StatsReader, authz Authorizer, publisher Publisher, requests Requests) QueuesUsecase {
	return QueuesUsecase{
		store: store, services: services, environments: environments,
		stats: stats, authz: authz, publisher: publisher, requests: requests,
	}
}

func (u QueuesUsecase) Get(ctx context.Context, environment, name string) (entities.Queue, error) {
	return u.store.Get(ctx, environment, name)
}

func (u QueuesUsecase) List(ctx context.Context, environment string) ([]entities.Queue, error) {
	return u.store.List(ctx, environment)
}

func (u QueuesUsecase) Versions(ctx context.Context, environment, name string) ([]entities.Version, error) {
	q, err := u.store.Get(ctx, environment, name)
	if err != nil {
		return nil, err
	}
	return u.store.Versions(ctx, q.ID, 0, 50)
}

func (u QueuesUsecase) Stats(ctx context.Context, environment, name string) (entities.Stats, bool, error) {
	q, err := u.store.Get(ctx, environment, name)
	if err != nil {
		return entities.Stats{}, false, err
	}
	st, ok := u.stats.Latest(q.ID)
	return st, ok, nil
}

func (u QueuesUsecase) editable(ctx context.Context, a actor.Actor, environment, name string) (entities.Queue, authz.Gate, error) {
	return u.gatedAs(ctx, a, authz.EditQueue, environment, name)
}

func (u QueuesUsecase) gatedAs(ctx context.Context, a actor.Actor, action authz.Action, environment, name string) (entities.Queue, authz.Gate, error) {
	q, err := u.store.Get(ctx, environment, name)
	if err != nil {
		return entities.Queue{}, "", err
	}
	gate, err := u.authz.Gate(ctx, a, action, resourceOf(q))
	return q, gate, err
}

func (u QueuesUsecase) operable(ctx context.Context, a actor.Actor, environment, name string) (entities.Queue, authz.Gate, error) {
	return u.operableAs(ctx, a, authz.EditQueue, environment, name)
}

func (u QueuesUsecase) operableAs(ctx context.Context, a actor.Actor, action authz.Action, environment, name string) (entities.Queue, authz.Gate, error) {
	q, gate, err := u.gatedAs(ctx, a, action, environment, name)
	gate, err = authz.Direct(gate, err)
	return q, gate, err
}

func resourceOf(q entities.Queue) authz.Resource {
	return authz.Resource{ServiceID: q.ConsumerID, Environment: q.Environment}
}

func (u QueuesUsecase) publish(ctx context.Context, a actor.Actor, gate authz.Gate, action string, q entities.Queue, details map[string]any) {
	u.publishAs(ctx, a, gate, authz.EditQueue, action, q, details)
}

func (u QueuesUsecase) publishAs(ctx context.Context, a actor.Actor, gate authz.Gate, gated authz.Action, action string, q entities.Queue, details map[string]any) {
	u.publisher.Publish(ctx, events.Event{
		ActorID: a.UserID, ActorLogin: a.Login, TokenID: a.Token.ID, TokenName: a.Token.Name, Action: action, TargetKind: events.TargetQueue,
		TargetID: q.ID, TargetName: q.Name, ServiceID: q.ConsumerID, Environment: q.Environment, Details: events.WithApproval(a, details),
	})
	authz.PublishBypass(ctx, u.publisher, gate, a, gated, resourceOf(q))
}
