package configs_test

import (
	"context"
	"testing"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/scope"
	"github.com/stretchr/testify/require"
)

type devOnTheService struct{}

func (devOnTheService) RoleOf(_ context.Context, serviceID, _ string) (string, error) {
	if serviceID != "s1" {
		return "", nil
	}
	return "dev", nil
}

type unprotected struct{}

func (unprotected) IsProtected(context.Context, string) (bool, error) { return false, nil }

func withToken(scopes ...scope.Scope) actor.Actor {
	a := ana
	a.Token = actor.Token{ID: "tok", Name: "agent", Scopes: scopes}
	return a
}

func Test_Secrets_NeedTheSecretsScopeNotConfig(t *testing.T) {
	f := newFixtureAuthorizedBy(t, authz.NewPolicy(devOnTheService{}, unprotected{}))
	configOnly, secrets := withToken(scope.Config), withToken(scope.Secrets)

	_, setRefused := f.usecase.SetSecret(ctx, configOnly, "api", "dev", "TOKEN", "x")
	_, setErr := f.usecase.SetSecret(ctx, secrets, "api", "dev", "TOKEN", "x")
	_, unsetRefused := f.usecase.UnsetSecret(ctx, configOnly, "api", "dev", "TOKEN")
	_, unsetErr := f.usecase.UnsetSecret(ctx, secrets, "api", "dev", "TOKEN")

	require.Equal(t, apperror.CodeMissingScope, apperror.CodeOf(setRefused))
	require.Equal(t, apperror.CodeMissingScope, apperror.CodeOf(unsetRefused))
	require.NoError(t, setErr)
	require.NoError(t, unsetErr)
}
