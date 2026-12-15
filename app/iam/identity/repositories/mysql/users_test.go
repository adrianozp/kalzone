package mysql_test

import (
	"context"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/iam/identity/entities"
	"github.com/adrianozp/kalzone/app/iam/identity/repositories/mysql"
	"github.com/adrianozp/kalzone/internal/testdb"
	"github.com/stretchr/testify/require"
)

func Test_Users_ManyPeopleCanHaveNoGitHubAccount(t *testing.T) {
	ctx := context.Background()
	repo := mysql.NewUserRepository(testdb.Open(t))
	require.NoError(t, repo.Save(ctx, entities.User{ID: "u1", GitHubID: 42, Login: "ana", CreatedAt: created, LastLoginAt: created}))
	require.NoError(t, repo.Save(ctx, entities.User{ID: "u2", Login: "bea", CreatedAt: created, LastLoginAt: created}))
	require.NoError(t, repo.Save(ctx, entities.User{ID: "u3", Login: "cai", CreatedAt: created, LastLoginAt: created}))

	ana, err := repo.FindByGitHubID(ctx, 42)
	require.NoError(t, err)
	cai, err := repo.FindByLogin(ctx, "cai")
	require.NoError(t, err)

	require.Equal(t, "ana", ana.Login)
	require.Zero(t, cai.GitHubID)
}

func Test_Sessions_DeleteExpiredKeepsLiveOnes(t *testing.T) {
	ctx := context.Background()
	repo := mysql.NewSessionRepository(testdb.Open(t))
	require.NoError(t, repo.Create(ctx, entities.Session{TokenHash: "old", UserID: "u1", CreatedAt: created, ExpiresAt: created.Add(time.Hour)}))
	require.NoError(t, repo.Create(ctx, entities.Session{TokenHash: "new", UserID: "u1", CreatedAt: created, ExpiresAt: created.Add(3 * time.Hour)}))

	swept, err := repo.DeleteExpired(ctx, created.Add(2*time.Hour))
	_, live := repo.Find(ctx, "new")

	require.NoError(t, err)
	require.Equal(t, 1, swept)
	require.NoError(t, live)
}
