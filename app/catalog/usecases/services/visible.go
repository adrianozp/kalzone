package services

import (
	"context"

	"github.com/klzn-labs/kalzone/app/catalog/entities"
	"github.com/klzn-labs/kalzone/pkg/actor"
	"github.com/klzn-labs/kalzone/pkg/apperror"
)

var errNotVisible = apperror.NotFound("service not found").WithHint("list services with GET /api/v1/services")

func (u ServicesUsecase) GetFor(ctx context.Context, a actor.Actor, slug string) (entities.Service, error) {
	s, err := u.store.FindBySlug(ctx, slug)
	if err != nil {
		return entities.Service{}, err
	}
	if !a.Sees(s.ID) {
		return entities.Service{}, errNotVisible
	}
	return s, nil
}

func (u ServicesUsecase) ListFor(ctx context.Context, a actor.Actor) ([]entities.Service, error) {
	return u.store.List(ctx, VisibleTo(a))
}

func VisibleTo(a actor.Actor) entities.ServiceFilter {
	ids, all := a.ServiceScope()
	if all {
		return entities.ServiceFilter{}
	}
	return entities.ServiceFilter{IDs: append([]string{}, ids...)}
}
