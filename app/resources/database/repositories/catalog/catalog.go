package catalog

import (
	"context"

	"github.com/adrianozp/kalzone/app/resources/database/usecases/databases"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
)

type ServiceFinder interface {
	Get(ctx context.Context, slug string) (catalog.Service, error)
	GetByID(ctx context.Context, id string) (catalog.Service, error)
}

type ProtectionReader interface {
	IsProtected(ctx context.Context, environment string) (bool, error)
}

type Lookup struct {
	services     ServiceFinder
	environments ProtectionReader
}

func NewLookup(services ServiceFinder, environments ProtectionReader) Lookup {
	return Lookup{services: services, environments: environments}
}

func (l Lookup) FindService(ctx context.Context, slug string) (databases.ServiceRef, error) {
	s, err := l.services.Get(ctx, slug)
	return refOf(s), err
}

func (l Lookup) FindServiceByID(ctx context.Context, id string) (databases.ServiceRef, error) {
	s, err := l.services.GetByID(ctx, id)
	return refOf(s), err
}

func refOf(s catalog.Service) databases.ServiceRef {
	return databases.ServiceRef{ID: s.ID, Slug: s.Slug}
}

func (l Lookup) IsProtected(ctx context.Context, environment string) (bool, error) {
	return l.environments.IsProtected(ctx, environment)
}
