package search

import (
	"cmp"
	"context"
	"slices"

	"github.com/adrianozp/kalzone/app/services/envconfig/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

var errKey = apperror.Invalid("key must be a variable name in UPPER_SNAKE_CASE").WithField("key").
	WithHint("send ?key=LOG_LEVEL; the match is exact")

type Store interface {
	Search(ctx context.Context, key, environment string) ([]entities.Match, error)
}

type Directory interface {
	Services(ctx context.Context) ([]entities.ServiceRef, error)
}

type EnvironmentLookup interface {
	EnvironmentExists(ctx context.Context, slug string) error
}

type Query struct {
	Key         string
	Environment string
}

type SearchUsecase struct {
	store        Store
	directory    Directory
	environments EnvironmentLookup
}

func NewSearchUsecase(store Store, directory Directory, environments EnvironmentLookup) SearchUsecase {
	return SearchUsecase{store: store, directory: directory, environments: environments}
}

func (u SearchUsecase) Find(ctx context.Context, a actor.Actor, q Query) ([]entities.Match, error) {
	if err := u.check(ctx, q); err != nil {
		return nil, err
	}
	visible, err := u.visibleServices(ctx, a)
	if err != nil {
		return nil, err
	}
	matches, err := u.store.Search(ctx, q.Key, q.Environment)
	if err != nil {
		return nil, err
	}
	return within(matches, visible), nil
}

func (u SearchUsecase) check(ctx context.Context, q Query) error {
	if !entities.IsName(q.Key) {
		return errKey
	}
	if q.Environment == "" {
		return nil
	}
	return u.environments.EnvironmentExists(ctx, q.Environment)
}

func (u SearchUsecase) visibleServices(ctx context.Context, a actor.Actor) (map[string]entities.ServiceRef, error) {
	services, err := u.directory.Services(ctx)
	if err != nil {
		return nil, err
	}
	visible := map[string]entities.ServiceRef{}
	for _, s := range services {
		if a.Sees(s.ID) {
			visible[s.ID] = s
		}
	}
	return visible, nil
}

func within(matches []entities.Match, visible map[string]entities.ServiceRef) []entities.Match {
	result := []entities.Match{}
	for _, m := range matches {
		if service, seen := visible[m.ServiceID]; seen {
			result = append(result, shown(m, service))
		}
	}
	slices.SortFunc(result, func(a, b entities.Match) int {
		return cmp.Or(cmp.Compare(a.ServiceSlug, b.ServiceSlug), cmp.Compare(a.Environment, b.Environment))
	})
	return result
}

func shown(m entities.Match, service entities.ServiceRef) entities.Match {
	m.ServiceSlug = service.Slug
	if m.Kind == entities.MatchSecret {
		m.Value = ""
	}
	return m
}
