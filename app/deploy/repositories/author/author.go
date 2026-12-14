package author

import (
	"context"

	"github.com/klzn-labs/kalzone/app/identity/entities"
)

type Users interface {
	FindByIDs(ctx context.Context, ids []string) ([]entities.User, error)
}

type Names struct {
	users Users
}

func NewNames(users Users) Names {
	return Names{users: users}
}

func (n Names) LoginOf(ctx context.Context, userID string) (string, error) {
	found, err := n.users.FindByIDs(ctx, []string{userID})
	if err != nil || len(found) == 0 {
		return userID, err
	}
	return found[0].Login, nil
}
