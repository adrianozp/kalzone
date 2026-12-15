package platform

import (
	"context"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

var errNotReported = apperror.NotFound("platform component not reported yet").WithHint("the agent reports it every status tick")

type Store interface {
	SavePlatform(ctx context.Context, c entities.PlatformComponent) error
	Platform(ctx context.Context, name string) (entities.PlatformComponent, bool, error)
}

type PlatformUsecase struct {
	store Store
}

func NewPlatformUsecase(store Store) PlatformUsecase {
	return PlatformUsecase{store: store}
}

func (u PlatformUsecase) Component(ctx context.Context, name string) (entities.PlatformComponent, error) {
	if !entities.IsPlatformComponent(name) {
		return entities.PlatformComponent{}, errUnknownComponent
	}
	c, found, err := u.store.Platform(ctx, name)
	if err == nil && !found {
		return entities.PlatformComponent{Name: name}, errNotReported
	}
	return c, err
}
