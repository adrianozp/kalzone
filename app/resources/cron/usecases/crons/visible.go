package crons

import (
	"context"
	"slices"

	"github.com/adrianozp/kalzone/app/resources/cron/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

var errNotVisible = apperror.NotFound("cron not found").WithHint("list crons with GET /api/v1/crons")

func (u CronsUsecase) GetFor(ctx context.Context, a actor.Actor, environment, name string) (entities.Cron, error) {
	c, err := u.store.Get(ctx, environment, name)
	if err != nil {
		return entities.Cron{}, err
	}
	if !a.Sees(c.ServiceID) {
		return entities.Cron{}, errNotVisible
	}
	return c, nil
}

func (u CronsUsecase) ListFor(ctx context.Context, a actor.Actor, environment string) ([]entities.Cron, error) {
	list, err := u.store.List(ctx, environment)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(list, func(c entities.Cron) bool { return !a.Sees(c.ServiceID) }), nil
}

func (u CronsUsecase) RunsFor(ctx context.Context, a actor.Actor, environment, name string) ([]entities.Run, error) {
	c, err := u.GetFor(ctx, a, environment, name)
	if err != nil {
		return nil, err
	}
	return u.store.Runs(ctx, c.ID, entities.KeptRuns)
}

func (u CronsUsecase) LatestRun(ctx context.Context, c entities.Cron) (entities.Run, bool, error) {
	runs, err := u.store.Runs(ctx, c.ID, 1)
	if err != nil || len(runs) == 0 {
		return entities.Run{}, false, err
	}
	return runs[0], true, nil
}
