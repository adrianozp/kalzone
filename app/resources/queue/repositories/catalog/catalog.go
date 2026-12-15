package catalog

import (
	"context"

	"github.com/adrianozp/kalzone/app/resources/queue/usecases/queues"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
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

func (l Lookup) FindService(ctx context.Context, slug string) (queues.ServiceRef, error) {
	s, err := l.services.Get(ctx, slug)
	return queues.ServiceRef{ID: s.ID, Slug: s.Slug}, err
}

func (l Lookup) FindServiceByID(ctx context.Context, id string) (queues.ServiceRef, error) {
	s, err := l.services.GetByID(ctx, id)
	return queues.ServiceRef{ID: s.ID, Slug: s.Slug}, err
}

func (l Lookup) EnvironmentExists(ctx context.Context, slug string) error {
	_, err := l.environments.Get(ctx, slug)
	return err
}

func (l Lookup) SlugOf(ctx context.Context, id string) (string, error) {
	s, err := l.services.GetByID(ctx, id)
	return s.Slug, err
}
