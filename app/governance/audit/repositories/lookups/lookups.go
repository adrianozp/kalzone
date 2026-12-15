package lookups

import (
	"context"

	"github.com/adrianozp/kalzone/app/governance/audit/entities"
	identity "github.com/adrianozp/kalzone/app/iam/identity/entities"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
)

type ServiceFinder interface {
	Get(ctx context.Context, slug string) (catalog.Service, error)
}

type UserFinder interface {
	FindByLogin(ctx context.Context, login string) (identity.User, error)
}

type Resolver struct {
	services ServiceFinder
	users    UserFinder
}

func NewResolver(services ServiceFinder, users UserFinder) Resolver {
	return Resolver{services: services, users: users}
}

func (r Resolver) Resolve(ctx context.Context, q entities.Query) (entities.Filter, error) {
	filter := entities.Filter{Environment: q.Environment, TokenID: q.Token, Before: q.Before, Limit: q.Limit}
	var err error
	if filter.ServiceID, err = resolveIf(ctx, q.Service, r.serviceID); err != nil {
		return entities.Filter{}, err
	}
	filter.ActorID, err = resolveIf(ctx, q.Actor, r.userID)
	return filter, err
}

func resolveIf(ctx context.Context, value string, resolve func(context.Context, string) (string, error)) (string, error) {
	if value == "" {
		return "", nil
	}
	return resolve(ctx, value)
}

func (r Resolver) serviceID(ctx context.Context, slug string) (string, error) {
	s, err := r.services.Get(ctx, slug)
	return s.ID, err
}

func (r Resolver) userID(ctx context.Context, login string) (string, error) {
	u, err := r.users.FindByLogin(ctx, login)
	return u.ID, err
}
