package services_test

import (
	"testing"

	"github.com/klzn-labs/kalzone/app/catalog/entities"
	"github.com/klzn-labs/kalzone/pkg/actor"
	"github.com/klzn-labs/kalzone/pkg/apperror"
	"github.com/stretchr/testify/require"
)

func Test_GetFor_HidesServicesThePersonHasNoRoleOn(t *testing.T) {
	_, _, _, usecase := setup(entities.Service{ID: "s1", Slug: "api"})
	outsider := actor.Actor{UserID: "zed", Login: "zed", Services: []string{"s2"}}

	_, hidden := usecase.GetFor(ctx, outsider, "api")
	found, err := usecase.GetFor(ctx, ana, "api")

	require.ErrorIs(t, hidden, apperror.NotFound(""))
	require.NoError(t, err)
	require.Equal(t, "s1", found.ID)
}
