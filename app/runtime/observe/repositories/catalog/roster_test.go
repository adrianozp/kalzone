package catalog_test

import (
	"context"
	"testing"
	"time"

	identity "github.com/adrianozp/kalzone/app/iam/identity/entities"
	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/adrianozp/kalzone/app/runtime/observe/repositories/catalog"
	"github.com/stretchr/testify/require"
)

type userList []identity.User

func (l userList) List(context.Context) ([]identity.User, error) { return l, nil }

func Test_People_NamesEveryoneButRemovedPeople(t *testing.T) {
	removedAt := time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)
	users := userList{{ID: "u1", Login: "bob"}, {ID: "u2", Login: "root", Admin: true}, {ID: "u3", Login: "gone", DisabledAt: &removedAt}}

	people, err := catalog.NewRoster(users).People(context.Background())

	require.NoError(t, err)
	require.Equal(t, []entities.Person{{Login: "bob"}, {Login: "root", Admin: true}}, people)
}
