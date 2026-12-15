package catalog

import (
	"context"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
)

type ServiceFinder interface {
	Get(ctx context.Context, slug string) (catalog.Service, error)
}

type Lookup struct {
	services ServiceFinder
}

func NewLookup(services ServiceFinder) Lookup {
	return Lookup{services: services}
}

func (l Lookup) FindService(ctx context.Context, slug string) (entities.LogSource, error) {
	s, err := l.services.Get(ctx, slug)
	return entities.LogSource{ID: s.ID, Slug: s.Slug}, err
}
