package platform

import (
	"context"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

var errNotReported = apperror.NotFound("platform component not reported yet").WithHint("the agent reports it every status tick")

type Store interface {
	Platform(ctx context.Context, name string) (workloads.PlatformComponent, bool, error)
}

type PlatformUsecase struct {
	store Store
}

func NewPlatformUsecase(store Store) PlatformUsecase {
	return PlatformUsecase{store: store}
}

func (u PlatformUsecase) Component(ctx context.Context, name string) (workloads.PlatformComponent, error) {
	if !workloads.IsPlatformComponent(name) {
		return workloads.PlatformComponent{}, apperror.NotFound("unknown platform component")
	}
	c, found, err := u.store.Platform(ctx, name)
	if err == nil && !found {
		return workloads.PlatformComponent{Name: name}, errNotReported
	}
	return c, err
}
