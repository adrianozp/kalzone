package mysql_test

import (
	"context"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/iam/access/entities"
	"github.com/adrianozp/kalzone/app/iam/access/repositories/mysql"
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/internal/testdb"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

func grant(serviceID, userID string, role authz.Role) entities.Grant {
	return entities.Grant{ServiceID: serviceID, UserID: userID, Role: role, CreatedAt: time.Now()}
}

func Test_Put_UpsertsTheRole(t *testing.T) {
	repo := mysql.NewRoleRepository(testdb.Open(t))
	require.NoError(t, repo.Put(ctx, grant("s1", "u1", authz.RoleDev)))
	require.NoError(t, repo.Put(ctx, grant("s1", "u1", authz.RoleMaintainer)))

	g, found, err := repo.Grant(ctx, "s1", "u1")
	count, countErr := repo.CountMaintainers(ctx, "s1")

	require.NoError(t, err)
	require.NoError(t, countErr)
	require.True(t, found)
	require.Equal(t, authz.RoleMaintainer, g.Role)
	require.EqualValues(t, 1, count)
}

func Test_Grant_IsMissingForSomeoneWithoutARole(t *testing.T) {
	_, found, err := mysql.NewRoleRepository(testdb.Open(t)).Grant(ctx, "s1", "u1")

	require.NoError(t, err)
	require.False(t, found)
}

func Test_Grants_ListByServiceByUserAndByServices(t *testing.T) {
	repo := mysql.NewRoleRepository(testdb.Open(t))
	require.NoError(t, repo.Put(ctx, grant("s1", "u1", authz.RoleViewer)))
	require.NoError(t, repo.Put(ctx, grant("s2", "u1", authz.RoleDev)))
	require.NoError(t, repo.Put(ctx, grant("s2", "u2", authz.RoleMaintainer)))
	require.NoError(t, repo.Delete(ctx, "s1", "u1"))

	ofService, err := repo.GrantsOfService(ctx, "s2")
	require.NoError(t, err)
	ofUser, err := repo.GrantsOfUser(ctx, "u1")
	require.NoError(t, err)
	on, err := repo.GrantsOn(ctx, []string{"s1", "s2"})
	require.NoError(t, err)

	require.Len(t, ofService, 2)
	require.Len(t, ofUser, 1)
	require.Equal(t, "s2", ofUser[0].ServiceID)
	require.Len(t, on, 2)
}
