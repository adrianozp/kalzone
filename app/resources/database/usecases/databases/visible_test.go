package databases_test

import (
	"testing"

	"github.com/adrianozp/kalzone/app/resources/database/usecases/databases"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/stretchr/testify/require"
)

var outsider = actor.Actor{UserID: "u-zed", Login: "zed", Services: []string{"s-other"}}

func Test_GetFor_ShowsADatabaseOnlyToPeopleOfAServiceUsingIt(t *testing.T) {
	f := newFixture(t)
	f.created(t, shopDraft())
	f.attached(t, "dev", "shop", "shop")

	_, hidden := f.open().GetFor(ctx, outsider, "dev", "shop")
	f.attached(t, "dev", "shop", "other")
	got, err := f.open().GetFor(ctx, outsider, "dev", "shop")

	require.Equal(t, apperror.CodeNotFound, apperror.CodeOf(hidden))
	require.NoError(t, err)
	require.Equal(t, "shop", got.Name)
}

func Test_ListFor_FiltersByVisibility(t *testing.T) {
	f := newFixture(t)
	f.created(t, shopDraft())
	f.created(t, databases.Draft{Name: "reviews", Environment: "dev"})
	f.attached(t, "dev", "reviews", "other")

	visible, err := f.open().ListFor(ctx, outsider, "dev")
	require.NoError(t, err)
	all, err := f.open().ListFor(ctx, ana, "")
	require.NoError(t, err)

	require.Len(t, visible, 1)
	require.Equal(t, "reviews", visible[0].Name)
	require.Len(t, all, 2)
}

func Test_AttachmentsFor_MarksDraining(t *testing.T) {
	f := newFixture(t)
	f.created(t, shopDraft())
	f.attached(t, "dev", "shop", "shop", "worker")
	_, _ = f.open().Detach(ctx, ana, "dev", "shop", "worker")
	f.running["s-worker"] = true

	views, err := f.open().AttachmentsFor(ctx, ana, "dev", "shop")

	require.NoError(t, err)
	require.Len(t, views, 2)
	require.Equal(t, "shop", views[0].Service)
	require.False(t, views[0].Draining)
	require.Equal(t, "worker", views[1].Service)
	require.True(t, views[1].Draining)
	require.NotNil(t, views[1].DetachedAt)
}
