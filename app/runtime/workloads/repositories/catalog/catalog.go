package catalog

import (
	"context"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	services "github.com/adrianozp/kalzone/app/services/catalog/entities"
)

type ServiceFinder interface {
	Get(ctx context.Context, slug string) (services.Service, error)
	GetByID(ctx context.Context, id string) (services.Service, error)
}

type Lookup struct {
	services ServiceFinder
}

func NewLookup(services ServiceFinder) Lookup {
	return Lookup{services: services}
}

func (l Lookup) FindService(ctx context.Context, slug string) (entities.ServiceRef, error) {
	s, err := l.services.Get(ctx, slug)
	return serviceRef(s), err
}

func (l Lookup) FindServiceByID(ctx context.Context, id string) (entities.ServiceRef, error) {
	s, err := l.services.GetByID(ctx, id)
	return serviceRef(s), err
}

func serviceRef(s services.Service) entities.ServiceRef {
	return entities.ServiceRef{ID: s.ID, Slug: s.Slug, Decommissioning: s.Decommissioning()}
}
