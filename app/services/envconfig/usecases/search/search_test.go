package search_test

import (
	"context"
	"testing"

	"github.com/adrianozp/kalzone/app/services/envconfig/entities"
	"github.com/adrianozp/kalzone/app/services/envconfig/usecases/search"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

type store []entities.Match

func (s store) Search(_ context.Context, key, environment string) ([]entities.Match, error) {
	result := []entities.Match{}
	for _, m := range s {
		if environment == "" || m.Environment == environment {
			result = append(result, m)
		}
	}
	return result, nil
}

type directory struct{}

func (directory) Services(context.Context) ([]entities.ServiceRef, error) {
	return []entities.ServiceRef{
		{ID: "s1", Slug: "worker"},
		{ID: "s2", Slug: "api"},
		{ID: "s3", Slug: "billing"},
	}, nil
}

type environments struct{}

func (environments) EnvironmentExists(_ context.Context, slug string) error {
	if slug != "dev" && slug != "prod" {
		return apperror.NotFound("environment not found")
	}
	return nil
}

var matches = store{
	{ServiceID: "s1", Environment: "prod", Revision: 7, Kind: entities.MatchSecret},
	{ServiceID: "s2", Environment: "prod", Revision: 12, Kind: entities.MatchEnv, Value: "info"},
	{ServiceID: "s3", Environment: "dev", Revision: 3, Kind: entities.MatchEnv, Value: "debug"},
	{ServiceID: "gone", Environment: "dev", Revision: 1, Kind: entities.MatchEnv, Value: "x"},
}

var anaToken = actor.Actor{UserID: "ana", Services: []string{"s1", "s2"}, Token: actor.Token{ID: "k1"}}

func usecase() search.SearchUsecase {
	return search.NewSearchUsecase(matches, directory{}, environments{})
}

func Test_Find_OrdersMatchesByServiceAndHidesServicesWithoutARole(t *testing.T) {
	found, err := usecase().Find(ctx, anaToken, search.Query{Key: "LOG_LEVEL"})

	require.NoError(t, err)
	require.Equal(t, []entities.Match{
		{ServiceID: "s2", ServiceSlug: "api", Environment: "prod", Revision: 12, Kind: entities.MatchEnv, Value: "info"},
		{ServiceID: "s1", ServiceSlug: "worker", Environment: "prod", Revision: 7, Kind: entities.MatchSecret},
	}, found)
}

func Test_Find_NarrowsByEnvironment(t *testing.T) {
	session := actor.Actor{UserID: "ana", Services: []string{"s1", "s2", "s3"}}

	prod, err := usecase().Find(ctx, session, search.Query{Key: "LOG_LEVEL", Environment: "prod"})

	require.NoError(t, err)
	require.Len(t, prod, 2)
}

func Test_Find_RefusesBadKeysAndUnknownEnvironments(t *testing.T) {
	_, missing := usecase().Find(ctx, anaToken, search.Query{})
	_, path := usecase().Find(ctx, anaToken, search.Query{Key: `A"].x`})
	_, env := usecase().Find(ctx, anaToken, search.Query{Key: "A", Environment: "qa"})

	require.Equal(t, "key", missing.(*apperror.AppError).Field)
	require.Equal(t, "key", path.(*apperror.AppError).Field)
	require.ErrorIs(t, env, apperror.NotFound(""))
}

func Test_Find_NeverShowsASecretValue(t *testing.T) {
	leaky := store{{ServiceID: "s1", Environment: "prod", Revision: 7, Kind: entities.MatchSecret, Value: "hunter2"}}

	found, err := search.NewSearchUsecase(leaky, directory{}, environments{}).Find(ctx, anaToken, search.Query{Key: "TOKEN"})

	require.NoError(t, err)
	require.Len(t, found, 1)
	require.Empty(t, found[0].Value)
	require.Equal(t, entities.MatchSecret, found[0].Kind)
}
