package catalog_test

import (
	"context"
	"testing"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/runtime/workloads/repositories/catalog"
	services "github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/stretchr/testify/require"
)

type finder struct{ service services.Service }

func (f finder) Get(context.Context, string) (services.Service, error)     { return f.service, nil }
func (f finder) GetByID(context.Context, string) (services.Service, error) { return f.service, nil }

func Test_FindService_MapsDecommissioning(t *testing.T) {
	lookup := catalog.NewLookup(finder{services.Service{ID: "s1", Slug: "api", Status: services.StatusDecommissioning}})
	ref, err := lookup.FindService(context.Background(), "api")
	require.NoError(t, err)
	require.Equal(t, entities.ServiceRef{ID: "s1", Slug: "api", Decommissioning: true}, ref)
}

func Test_FindServiceByID_ActiveService(t *testing.T) {
	lookup := catalog.NewLookup(finder{services.Service{ID: "s1", Slug: "api", Status: services.StatusActive}})
	ref, err := lookup.FindServiceByID(context.Background(), "s1")
	require.NoError(t, err)
	require.Equal(t, entities.ServiceRef{ID: "s1", Slug: "api"}, ref)
}
