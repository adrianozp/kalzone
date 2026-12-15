package catalog

import (
	"context"

	"github.com/adrianozp/kalzone/app/iam/access/entities"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
)

type ServiceGetter interface {
	Get(ctx context.Context, slug string) (catalog.Service, error)
}

type Services struct {
	services ServiceGetter
}

func NewServices(services ServiceGetter) Services {
	return Services{services: services}
}

func (s Services) FindBySlug(ctx context.Context, slug string) (entities.Service, error) {
	svc, err := s.services.Get(ctx, slug)
	return entities.Service{ID: svc.ID, Slug: svc.Slug}, err
}
