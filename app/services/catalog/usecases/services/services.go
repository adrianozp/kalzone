package services

import (
	"context"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/events"
)

type ServiceStore interface {
	Create(ctx context.Context, s entities.Service) error
	Update(ctx context.Context, s entities.Service) error
	FindBySlug(ctx context.Context, slug string) (entities.Service, error)
	FindByID(ctx context.Context, id string) (entities.Service, error)
	List(ctx context.Context, filter entities.ServiceFilter) ([]entities.Service, error)
}

type Owners interface {
	GrantMaintainer(ctx context.Context, serviceID, userID string) error
}

type Authorizer interface {
	Can(ctx context.Context, a actor.Actor, action authz.Action, r authz.Resource) error
}

type Publisher interface {
	Publish(ctx context.Context, event events.Event)
}

type ServicesUsecase struct {
	store     ServiceStore
	owners    Owners
	authz     Authorizer
	publisher Publisher
}

func NewServicesUsecase(store ServiceStore, owners Owners, authz Authorizer, publisher Publisher) ServicesUsecase {
	return ServicesUsecase{store: store, owners: owners, authz: authz, publisher: publisher}
}

func (u ServicesUsecase) List(ctx context.Context, filter entities.ServiceFilter) ([]entities.Service, error) {
	return u.store.List(ctx, filter)
}

func (u ServicesUsecase) Get(ctx context.Context, slug string) (entities.Service, error) {
	return u.store.FindBySlug(ctx, slug)
}

func (u ServicesUsecase) GetByID(ctx context.Context, id string) (entities.Service, error) {
	return u.store.FindByID(ctx, id)
}

func serviceEvent(a actor.Actor, action string, s entities.Service, details map[string]any) events.Event {
	return events.Event{
		ActorID: a.UserID, ActorLogin: a.Login, TokenID: a.Token.ID, TokenName: a.Token.Name, Action: action,
		TargetKind: events.TargetService, TargetID: s.ID, TargetName: s.Slug, ServiceID: s.ID,
		Details: details,
	}
}

func (u ServicesUsecase) ForRepository(ctx context.Context, githubRepo string) ([]entities.Service, error) {
	return u.store.List(ctx, entities.ServiceFilter{GitHubRepo: githubRepo})
}
