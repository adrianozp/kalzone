package catalog

import (
	"context"

	identity "github.com/klzn-labs/kalzone/app/identity/entities"
	"github.com/klzn-labs/kalzone/app/observe/entities"
)

type UserLister interface {
	List(ctx context.Context) ([]identity.User, error)
}

type Roster struct {
	users UserLister
}

func NewRoster(users UserLister) Roster {
	return Roster{users: users}
}

func (r Roster) People(ctx context.Context) ([]entities.Person, error) {
	users, err := r.users.List(ctx)
	if err != nil {
		return nil, err
	}
	people := make([]entities.Person, 0, len(users))
	for _, u := range users {
		if !u.Disabled() {
			people = append(people, entities.Person{Login: u.Login, Name: u.Name, Admin: u.Admin})
		}
	}
	return people, nil
}
