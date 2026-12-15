package source_test

import (
	"context"
	"testing"

	"github.com/adrianozp/kalzone/app/iam/access/entities"
	"github.com/adrianozp/kalzone/app/iam/access/usecases/source"
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/stretchr/testify/require"
)

type grants []entities.Grant

func (g grants) Grant(_ context.Context, serviceID, userID string) (entities.Grant, bool, error) {
	for _, each := range g {
		if each.ServiceID == serviceID && each.UserID == userID {
			return each, true, nil
		}
	}
	return entities.Grant{}, false, nil
}

func (g grants) GrantsOfUser(_ context.Context, userID string) ([]entities.Grant, error) {
	result := []entities.Grant{}
	for _, each := range g {
		if each.UserID == userID {
			result = append(result, each)
		}
	}
	return result, nil
}

func (g grants) GrantsOn(context.Context, []string) ([]entities.Grant, error) {
	return g, nil
}

var roles = source.NewRoleSource(grants{
	{ServiceID: "s1", UserID: "u1", Role: authz.RoleDev},
	{ServiceID: "s2", UserID: "u1", Role: authz.RoleViewer},
	{ServiceID: "s2", UserID: "u2", Role: authz.RoleMaintainer},
})

func Test_RoleOf_IsEmptyWithoutAGrant(t *testing.T) {
	dev, err := roles.RoleOf(context.Background(), "s1", "u1")
	require.NoError(t, err)
	none, _ := roles.RoleOf(context.Background(), "s1", "u2")

	require.Equal(t, "dev", dev)
	require.Empty(t, none)
}

func Test_ServiceIDsOf_ListsEveryServiceThePersonHasARoleOn(t *testing.T) {
	ids, err := roles.ServiceIDsOf(context.Background(), "u1")

	require.NoError(t, err)
	require.Equal(t, []string{"s1", "s2"}, ids)
}

func Test_UserIDsOn_ListsEachPersonOnce(t *testing.T) {
	ids, err := roles.UserIDsOn(context.Background(), []string{"s1", "s2"})
	none, _ := roles.UserIDsOn(context.Background(), nil)

	require.NoError(t, err)
	require.Equal(t, []string{"u1", "u2"}, ids)
	require.Empty(t, none)
}
