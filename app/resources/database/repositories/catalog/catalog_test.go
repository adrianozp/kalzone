package catalog_test

import (
	"context"
	"testing"

	"github.com/adrianozp/kalzone/app/resources/database/repositories/catalog"
	"github.com/adrianozp/kalzone/app/resources/database/usecases/databases"
	catalogEntities "github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

var shop = catalogEntities.Service{ID: "s1", Slug: "shop"}

type services struct{}

func (services) Get(context.Context, string) (catalogEntities.Service, error) { return shop, nil }

func (services) GetByID(context.Context, string) (catalogEntities.Service, error) { return shop, nil }

type protection struct{}

func (protection) IsProtected(_ context.Context, env string) (bool, error) { return env == "prod", nil }

func lookup() catalog.Lookup {
	return catalog.NewLookup(services{}, protection{})
}

func Test_Lookup_MapsServicesAndProtection(t *testing.T) {
	var _ databases.Catalog = lookup()
	svc, err := lookup().FindService(ctx, "shop")
	require.NoError(t, err)
	require.Equal(t, databases.ServiceRef{ID: "s1", Slug: "shop"}, svc)
	byID, _ := lookup().FindServiceByID(ctx, "s1")
	require.Equal(t, svc, byID)
	protected, _ := lookup().IsProtected(ctx, "prod")
	require.True(t, protected)
}
