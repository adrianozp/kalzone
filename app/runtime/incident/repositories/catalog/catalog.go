package catalog

import (
	"context"

	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

type ServiceFinder interface {
	Get(ctx context.Context, slug string) (catalog.Service, error)
	GetByID(ctx context.Context, id string) (catalog.Service, error)
}

type EnvironmentFinder interface {
	Get(ctx context.Context, slug string) (catalog.Environment, error)
}

type Lookup struct {
	services     ServiceFinder
	environments EnvironmentFinder
}

func NewLookup(services ServiceFinder, environments EnvironmentFinder) Lookup {
	return Lookup{services: services, environments: environments}
}

func (l Lookup) FindService(ctx context.Context, slug string) (string, error) {
	s, err := l.services.Get(ctx, slug)
	return s.ID, err
}

func (l Lookup) ServiceSlug(ctx context.Context, id string) (string, error) {
	s, err := l.services.GetByID(ctx, id)
	if apperror.CodeOf(err) == apperror.CodeNotFound {
		return "", nil
	}
	return s.Slug, err
}

func (l Lookup) EnvironmentExists(ctx context.Context, slug string) error {
	_, err := l.environments.Get(ctx, slug)
	return err
}
