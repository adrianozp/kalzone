package web

import (
	"context"

	access "github.com/adrianozp/kalzone/app/iam/access/entities"
	"github.com/adrianozp/kalzone/app/iam/authz"
	identity "github.com/adrianozp/kalzone/app/iam/identity/entities"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
	deploy "github.com/adrianozp/kalzone/app/services/deploy/entities"
	envconfig "github.com/adrianozp/kalzone/app/services/envconfig/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
)

type GrantLister interface {
	GrantsOfUser(ctx context.Context, userID string) ([]access.Grant, error)
}

type ServiceLister interface {
	List(ctx context.Context, filter catalog.ServiceFilter) ([]catalog.Service, error)
}

type ConfigReader interface {
	Current(ctx context.Context, serviceSlug, environment string) (envconfig.Revision, error)
}

type LiveReader interface {
	Live(ctx context.Context, serviceSlug, environment string) (deploy.Deployment, bool, error)
}

type EnvironmentLister interface {
	List(ctx context.Context) ([]catalog.Environment, error)
}

type UserFinder interface {
	FindByIDs(ctx context.Context, ids []string) ([]identity.User, error)
}

type Authorizer interface {
	Can(ctx context.Context, a actor.Actor, action authz.Action, r authz.Resource) error
}

type Views struct {
	grants       GrantLister
	services     ServiceLister
	configs      ConfigReader
	live         LiveReader
	environments EnvironmentLister
	users        UserFinder
	authz        Authorizer
}

type ViewSources struct {
	Grants       GrantLister
	Services     ServiceLister
	Configs      ConfigReader
	Live         LiveReader
	Environments EnvironmentLister
	Users        UserFinder
	Authz        Authorizer
}

func NewViews(s ViewSources) Views {
	return Views{
		grants: s.Grants, services: s.Services, configs: s.Configs, live: s.Live,
		environments: s.Environments, users: s.Users, authz: s.Authz,
	}
}

func (v Views) Can(ctx context.Context, a actor.Actor, action authz.Action, r authz.Resource) bool {
	return v.authz.Can(ctx, a, action, r) == nil
}

func (v Views) Environments(ctx context.Context) ([]catalog.Environment, error) {
	return v.environments.List(ctx)
}

func (v Views) UsersByID(ctx context.Context, ids []string) (map[string]identity.User, error) {
	users, err := v.users.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]identity.User, len(users))
	for _, u := range users {
		byID[u.ID] = u
	}
	return byID, nil
}

func (v Views) ServicesByID(ctx context.Context, ids []string) (map[string]catalog.Service, error) {
	services, err := v.services.List(ctx, catalog.ServiceFilter{IDs: append([]string{}, ids...)})
	if err != nil {
		return nil, err
	}
	byID := make(map[string]catalog.Service, len(services))
	for _, s := range services {
		byID[s.ID] = s
	}
	return byID, nil
}
