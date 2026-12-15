package catalog

import (
	"context"

	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
)

type EnvironmentLister interface {
	List(ctx context.Context) ([]catalog.Environment, error)
}

type Directory struct {
	environments EnvironmentLister
}

func NewDirectory(environments EnvironmentLister) Directory {
	return Directory{environments: environments}
}

func (d Directory) Environments(ctx context.Context) ([]string, error) {
	all, err := d.environments.List(ctx)
	if err != nil {
		return nil, err
	}
	slugs := make([]string, 0, len(all))
	for _, env := range all {
		slugs = append(slugs, env.Slug)
	}
	return slugs, nil
}
