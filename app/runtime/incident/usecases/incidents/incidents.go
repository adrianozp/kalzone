package incidents

import (
	"context"
	"time"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/runtime/incident/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/clock"
	"github.com/adrianozp/kalzone/pkg/events"
)

type Store interface {
	Create(ctx context.Context, i entities.Incident) error
	Get(ctx context.Context, id string) (entities.Incident, error)
	Finish(ctx context.Context, i entities.Incident) error
	List(ctx context.Context, f entities.Filter) ([]entities.Incident, error)
}

type Catalog interface {
	FindService(ctx context.Context, slug string) (string, error)
	EnvironmentExists(ctx context.Context, slug string) error
}

type Authorizer interface {
	Gate(ctx context.Context, a actor.Actor, action authz.Action, r authz.Resource) (authz.Gate, error)
}

type Publisher interface {
	Publish(ctx context.Context, event events.Event)
}

type IncidentsUsecase struct {
	store     Store
	catalog   Catalog
	authz     Authorizer
	publisher Publisher
}

func NewIncidentsUsecase(store Store, catalog Catalog, authz Authorizer, publisher Publisher) IncidentsUsecase {
	return IncidentsUsecase{store: store, catalog: catalog, authz: authz, publisher: publisher}
}

func (u IncidentsUsecase) allowed(ctx context.Context, a actor.Actor, serviceID, environment string) error {
	_, err := authz.Direct(u.authz.Gate(ctx, a, authz.RecordIncident, authz.Resource{ServiceID: serviceID, Environment: environment}))
	return err
}

func (u IncidentsUsecase) publish(ctx context.Context, a actor.Actor, action string, i entities.Incident) {
	u.publisher.Publish(ctx, events.Event{
		ActorID: a.UserID, ActorLogin: a.Login, TokenID: a.Token.ID, TokenName: a.Token.Name, Action: action, TargetKind: events.TargetIncident,
		TargetID: i.ID, TargetName: i.Alert, ServiceID: i.ServiceID, Environment: i.Environment,
		Details: map[string]any{"status": string(i.Status), "services": i.Services},
	})
}

func now() time.Time {
	return clock.Now().UTC().Truncate(time.Millisecond)
}
