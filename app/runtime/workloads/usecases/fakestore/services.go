package fakestore

import (
	"context"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

var (
	API     = entities.ServiceRef{ID: "s1", Slug: "api"}
	Worker  = entities.ServiceRef{ID: "s2", Slug: "worker"}
	Retired = entities.ServiceRef{ID: "s3", Slug: "retired", Decommissioning: true}
)

type Services struct{}

func (Services) FindService(_ context.Context, slug string) (entities.ServiceRef, error) {
	return find(func(s entities.ServiceRef) bool { return s.Slug == slug })
}

func (Services) FindServiceByID(_ context.Context, id string) (entities.ServiceRef, error) {
	return find(func(s entities.ServiceRef) bool { return s.ID == id })
}

func find(match func(entities.ServiceRef) bool) (entities.ServiceRef, error) {
	for _, s := range []entities.ServiceRef{API, Worker, Retired} {
		if match(s) {
			return s, nil
		}
	}
	return entities.ServiceRef{}, apperror.NotFound("service not found").WithHint("list services with GET /api/v1/services")
}
