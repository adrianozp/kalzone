package users

import (
	"context"
	"slices"

	"github.com/adrianozp/kalzone/app/iam/identity/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

var errNotVisible = apperror.NotFound("user not found").WithHint("you see people who have a role on one of your services")

func (u UsersUsecase) ListFor(ctx context.Context, a actor.Actor) ([]entities.User, error) {
	ids, all, err := u.visibleIDs(ctx, a)
	switch {
	case err != nil:
		return nil, err
	case all:
		return u.users.List(ctx)
	}
	return u.users.FindByIDs(ctx, ids)
}

func (u UsersUsecase) GetFor(ctx context.Context, a actor.Actor, login string) (entities.User, error) {
	user, err := u.users.FindByLogin(ctx, login)
	if err != nil {
		return entities.User{}, err
	}
	ids, all, err := u.visibleIDs(ctx, a)
	if err != nil {
		return entities.User{}, err
	}
	if !all && !slices.Contains(ids, user.ID) {
		return entities.User{}, errNotVisible
	}
	return user, nil
}

func (u UsersUsecase) visibleIDs(ctx context.Context, a actor.Actor) ([]string, bool, error) {
	services, all := a.ServiceScope()
	if all {
		return nil, true, nil
	}
	ids, err := u.members.UserIDsOn(ctx, services)
	return append(ids, a.UserID), false, err
}
