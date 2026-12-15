package catalog

import (
	"context"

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

func (s Services) IDBySlug(ctx context.Context, slug string) (string, error) {
	service, err := s.services.Get(ctx, slug)
	return service.ID, err
}
