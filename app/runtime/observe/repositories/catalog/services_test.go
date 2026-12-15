package catalog_test

import (
	"context"
	"testing"

	database "github.com/adrianozp/kalzone/app/resources/database/entities"
	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/adrianozp/kalzone/app/runtime/observe/repositories/catalog"
	catalogEntities "github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/stretchr/testify/require"
)

type lister []catalogEntities.Service

func (l lister) List(context.Context, catalogEntities.ServiceFilter) ([]catalogEntities.Service, error) {
	return l, nil
}

type attachments map[string][]database.Database

func (a attachments) AttachedTo(_ context.Context, serviceID string) ([]database.Database, error) {
	return a[serviceID], nil
}

func Test_Services_MapsAttachmentsPerService(t *testing.T) {
	services := lister{{ID: "s1", Slug: "api", Name: "API"}, {ID: "s2", Slug: "web", Name: "Web"}}
	attached := attachments{"s1": {{Environment: "prod", Schema: "orders", Username: "kz_orders", MaxConnections: 30}}}

	got, err := catalog.NewServices(services, attached).Services(context.Background())

	require.NoError(t, err)
	require.Equal(t, []entities.Service{
		{ID: "s1", Slug: "api", Name: "API", Databases: []entities.Database{{Environment: "prod", Schema: "orders", User: "kz_orders", MaxConnections: 30}}},
		{ID: "s2", Slug: "web", Name: "Web", Databases: []entities.Database{}},
	}, got)
}

func Test_Services_LeavesOutServicesBeingDeleted(t *testing.T) {
	services := lister{{ID: "s1", Slug: "api"}, {ID: "s2", Slug: "old", Status: catalogEntities.StatusDecommissioning}}

	got, err := catalog.NewServices(services, attachments{}).Services(context.Background())

	require.NoError(t, err)
	require.Len(t, got, 1)
	require.Equal(t, "api", got[0].Slug)
}
