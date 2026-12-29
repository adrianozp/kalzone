package tokens_test

import (
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/iam/identity/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/scope"
	"github.com/stretchr/testify/require"
)

func Test_Create_IssuesAPlatTokenAndStoresOnlyItsHash(t *testing.T) {
	f := newFixture()

	issued, err := f.usecase.Create(ctx, ana, draftOf("read", "deploy"))

	require.NoError(t, err)
	stored := f.store.byID[issued.Token.ID]
	require.Regexp(t, `^plat_[0-9A-Za-z]{43}$`, issued.Secret)
	require.Equal(t, entities.HashToken(issued.Secret), stored.Hash)
	require.Equal(t, issued.Secret[5:13], stored.Prefix)
	require.Equal(t, "u-ana", stored.OwnerID)
	require.Equal(t, []scope.Scope{scope.Read, scope.Deploy}, stored.Scopes)
	require.Equal(t, now.Add(90*24*time.Hour), stored.ExpiresAt)
	require.Equal(t, []string{"token.created"}, f.events.actions)
}

func Test_Create_NamesAreUniquePerOwner(t *testing.T) {
	f := newFixture()
	_, err := f.usecase.Create(ctx, ana, draftOf("read"))
	require.NoError(t, err)

	_, again := f.usecase.Create(ctx, ana, draftOf("read"))
	_, otherOwner := f.usecase.Create(ctx, ops, draftOf("read"))

	require.ErrorIs(t, again, apperror.Conflict(""))
	require.NoError(t, otherOwner)
}

func Test_Create_ARevokedTokenFreesItsName(t *testing.T) {
	f := newFixture()
	first, err := f.usecase.Create(ctx, ana, draftOf("read"))
	require.NoError(t, err)
	require.NoError(t, f.usecase.Revoke(ctx, ana, first.Token.ID))

	second, err := f.usecase.Create(ctx, ana, draftOf("read"))

	require.NoError(t, err)
	require.NotEqual(t, first.Token.ID, second.Token.ID)
}

func Test_Create_BypassOnlyFromAnAdminSession(t *testing.T) {
	f := newFixture()
	d := draftOf("deploy", "protected")
	d.Bypass = true
	adminToken := agentOf(ops, scope.All, 365)
	adminToken.Token.Bypass = true

	_, member := f.usecase.Create(ctx, ana, d)
	_, viaToken := f.usecase.Create(ctx, adminToken, d)
	issued, admin := f.usecase.Create(ctx, ops, d)

	require.ErrorIs(t, member, apperror.Forbidden(""))
	require.ErrorIs(t, viaToken, apperror.Forbidden(""))
	require.NoError(t, admin)
	require.True(t, issued.Token.Bypass)
}

func Test_Create_FromATokenNeverEscalates(t *testing.T) {
	f := newFixture()
	parent := agentOf(ana, []scope.Scope{scope.TokensAdmin, scope.Read}, 30)

	_, scopeErr := f.usecase.Create(ctx, parent, lasting(30, draftOf("read", "deploy")))
	child, err := f.usecase.Create(ctx, parent, lasting(31, draftOf("read")))

	require.ErrorIs(t, scopeErr, apperror.Forbidden(""))
	require.NoError(t, err)
	require.Equal(t, parent.Token.ExpiresAt, child.Token.ExpiresAt)
	require.Equal(t, "parent", f.store.byID[child.Token.ID].CreatedByTokenID)
}

func Test_Create_FromATokenNeedsTokensAdmin(t *testing.T) {
	_, err := newFixture().usecase.Create(ctx, agentOf(ana, []scope.Scope{scope.Read}, 30), draftOf("read"))

	require.ErrorIs(t, err, apperror.MissingScope(""))
}

func Test_Revoke_OnlyTheOwnerOrAnAdminSession(t *testing.T) {
	f := newFixture()
	issued, err := f.usecase.Create(ctx, ana, draftOf("read"))
	require.NoError(t, err)
	adminToken := agentOf(ops, scope.All, 30)

	stranger := f.usecase.Revoke(ctx, adminToken, issued.Token.ID)
	require.ErrorIs(t, stranger, apperror.NotFound(""))
	require.NoError(t, f.usecase.Revoke(ctx, ops, issued.Token.ID))
	require.NoError(t, f.usecase.Revoke(ctx, ana, issued.Token.ID))

	require.NotNil(t, f.store.byID[issued.Token.ID].RevokedAt)
	require.Equal(t, []string{"token.created", "token.revoked"}, f.events.actions)
}

func Test_ListAll_OnlyForAnAdminSession(t *testing.T) {
	f := newFixture()

	_, member := f.usecase.ListAll(ctx, ana)
	_, viaToken := f.usecase.ListAll(ctx, agentOf(ops, scope.All, 30))
	_, admin := f.usecase.ListAll(ctx, ops)

	require.ErrorIs(t, member, apperror.Forbidden(""))
	require.ErrorIs(t, viaToken, apperror.Forbidden(""))
	require.NoError(t, admin)
}

func Test_Whoami_NamesTheOwnerAndToken(t *testing.T) {
	who, err := newFixture().usecase.Whoami(ctx, agentOf(ana, []scope.Scope{scope.Read}, 30))

	require.NoError(t, err)
	require.Equal(t, "ana", who.User.Login)
	require.Equal(t, "parent", who.Token.Name)
}

func naming(d entities.TokenDraft, slugs ...string) entities.TokenDraft {
	d.Services = slugs
	return d
}

func Test_Create_NamesOnlyServicesTheCreatorSees(t *testing.T) {
	f := newFixture()
	member := ana
	member.Services = []string{"id-api"}

	issued, err := f.usecase.Create(ctx, ops, naming(draftOf("read"), "web", "api", "web"))
	_, unseen := f.usecase.Create(ctx, member, naming(draftOf("read"), "api", "web"))

	require.NoError(t, err)
	require.Equal(t, []string{"id-api", "id-web"}, f.store.byID[issued.Token.ID].ServiceIDs)
	require.ErrorIs(t, unseen, apperror.NotFound(""))
}

func Test_Create_FromATokenThatNamesServicesNeverReachesMore(t *testing.T) {
	f := newFixture()
	parent := agentOf(ops, scope.All, 30)
	parent.Token.ServiceIDs = []string{"id-api"}

	inherited, err := f.usecase.Create(ctx, parent, draftOf("read"))
	_, wider := f.usecase.Create(ctx, parent, naming(draftOf("read"), "web"))

	require.NoError(t, err)
	require.Equal(t, []string{"id-api"}, f.store.byID[inherited.Token.ID].ServiceIDs)
	require.ErrorIs(t, wider, apperror.NotFound(""))
}
