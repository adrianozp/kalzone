package catalog

import (
	"context"

	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/adrianozp/kalzone/app/services/envconfig/entities"
)

type ServiceLister interface {
	List(ctx context.Context, filter catalog.ServiceFilter) ([]catalog.Service, error)
}

type Directory struct {
	services ServiceLister
}

func NewDirectory(services ServiceLister) Directory {
	return Directory{services: services}
}

func (d Directory) Services(ctx context.Context) ([]entities.ServiceRef, error) {
	list, err := d.services.List(ctx, catalog.ServiceFilter{})
	if err != nil {
		return nil, err
	}
	refs := make([]entities.ServiceRef, 0, len(list))
	for _, s := range list {
		refs = append(refs, entities.ServiceRef{ID: s.ID, Slug: s.Slug})
	}
	return refs, nil
}
