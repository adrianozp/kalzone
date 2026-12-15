package telemetry_test

import (
	"context"
	"testing"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/adrianozp/kalzone/app/runtime/observe/usecases/telemetry"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

type catalog struct{}

func (catalog) Services(context.Context) ([]entities.Service, error) {
	return []entities.Service{{ID: "s-api", Slug: "api"}, {ID: "s-other", Slug: "other"}}, nil
}

type directory struct{}

func (directory) Environments(context.Context) ([]string, error) {
	return []string{"dev", "prod"}, nil
}

type upstream struct{ call entities.LokiCall }

func (u *upstream) Loki(_ context.Context, call entities.LokiCall) (entities.TelemetryAnswer, error) {
	u.call = call
	return entities.TelemetryAnswer{Status: 200}, nil
}

func setup(allToken string) (*upstream, telemetry.TelemetryUsecase) {
	u := &upstream{}
	return u, telemetry.NewTelemetryUsecase(allToken, catalog{}, directory{}, u)
}

func loki(uc telemetry.TelemetryUsecase, token, path string) error {
	_, err := uc.Loki(ctx, telemetry.LokiRequest{Token: token, Call: entities.LokiCall{Method: "GET", Path: path}})
	return err
}

func Test_Loki_GivesTheAllTokenEveryTenant(t *testing.T) {
	up, uc := setup("all-token")

	require.NoError(t, loki(uc, "all-token", "/loki/api/v1/label/service/values"))

	require.Equal(t, []string{"api-dev", "api-prod", "other-dev", "other-prod", "controlplane", "platform", "fake"}, up.call.Tenants)
}

func Test_Loki_RefusesPushDeleteAndPathTricks(t *testing.T) {
	_, uc := setup("all-token")

	for _, path := range []string{"/loki/api/v1/push", "/loki/api/v1/delete", "/loki/api/v1/label/../push", "/config"} {
		require.Equal(t, apperror.CodeForbidden, apperror.CodeOf(loki(uc, "all-token", path)), path)
	}
}

func Test_Loki_TakesOnlyTheAllTokenAndIsOffWithoutIt(t *testing.T) {
	_, uc := setup("all-token")
	_, unset := setup("")

	require.Equal(t, apperror.CodeUnauthenticated, apperror.CodeOf(loki(uc, "other", "/loki/api/v1/labels")))
	require.Equal(t, apperror.CodeNotConfigured, apperror.CodeOf(loki(unset, "", "/loki/api/v1/labels")))
}
