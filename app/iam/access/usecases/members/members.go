package members

import (
	"context"

	"github.com/adrianozp/kalzone/app/iam/access/entities"
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/events"
)

type GrantStore interface {
	Put(ctx context.Context, g entities.Grant) error
	Delete(ctx context.Context, serviceID, userID string) error
	Grant(ctx context.Context, serviceID, userID string) (entities.Grant, bool, error)
	GrantsOfService(ctx context.Context, serviceID string) ([]entities.Grant, error)
	CountMaintainers(ctx context.Context, serviceID string) (int64, error)
}

type ServiceFinder interface {
	FindBySlug(ctx context.Context, slug string) (entities.Service, error)
}

type UserDirectory interface {
	FindByLogin(ctx context.Context, login string) (entities.UserRef, error)
	FindByIDs(ctx context.Context, ids []string) ([]entities.UserRef, error)
}

type Authorizer interface {
	Can(ctx context.Context, a actor.Actor, action authz.Action, r authz.Resource) error
}

type Publisher interface {
	Publish(ctx context.Context, event events.Event)
}

var (
	errInvalidRole       = apperror.Invalid("role must be viewer, dev or maintainer")
	errLastMaintainer    = apperror.New(apperror.CodeLastMaintainer, "a service needs at least one maintainer, make someone else maintainer first")
	errNotAMember        = apperror.NotFound("this person has no role on the service")
	errRemovedPerson     = apperror.Conflict("this person was removed")
	errServiceNotVisible = apperror.NotFound("service not found").WithHint("list services with GET /api/v1/services")
)

type MembersUsecase struct {
	store     GrantStore
	services  ServiceFinder
	users     UserDirectory
	authz     Authorizer
	publisher Publisher
}

func NewMembersUsecase(store GrantStore, services ServiceFinder, users UserDirectory, authz Authorizer, publisher Publisher) MembersUsecase {
	return MembersUsecase{store: store, services: services, users: users, authz: authz, publisher: publisher}
}

func (u MembersUsecase) List(ctx context.Context, a actor.Actor, serviceSlug string) ([]entities.Member, error) {
	service, err := u.services.FindBySlug(ctx, serviceSlug)
	if err != nil {
		return nil, err
	}
	if !a.Sees(service.ID) {
		return nil, errServiceNotVisible
	}
	grants, err := u.store.GrantsOfService(ctx, service.ID)
	if err != nil {
		return nil, err
	}
	return u.withUsers(ctx, grants)
}

func (u MembersUsecase) withUsers(ctx context.Context, grants []entities.Grant) ([]entities.Member, error) {
	ids := make([]string, 0, len(grants))
	for _, g := range grants {
		ids = append(ids, g.UserID)
	}
	users, err := u.users.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := map[string]entities.UserRef{}
	for _, user := range users {
		byID[user.ID] = user
	}
	result := make([]entities.Member, 0, len(grants))
	for _, g := range grants {
		result = append(result, entities.Member{User: byID[g.UserID], Role: g.Role, CreatedAt: g.CreatedAt})
	}
	return result, nil
}
