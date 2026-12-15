package mysql_test

import (
	"context"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/incident/entities"
	"github.com/adrianozp/kalzone/app/runtime/incident/repositories/mysql"
	"github.com/adrianozp/kalzone/internal/testdb"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

var at = time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC)

func incident(id, serviceID string, started time.Time) entities.Incident {
	return entities.Incident{
		ID: id, ServiceID: serviceID, Environment: "prod", Alert: "HighErrorRate", Services: []string{"places-api"},
		Status: entities.Investigating, Actions: []string{}, TokenID: "tok", StartedAt: started,
	}
}

func Test_Create_GetRoundTrips(t *testing.T) {
	repo := mysql.NewIncidentRepository(testdb.Open(t))
	i := incident("i1", "service", at)
	require.NoError(t, repo.Create(ctx, i))

	got, err := repo.Get(ctx, "i1")

	require.NoError(t, err)
	require.Equal(t, i, got)
}

func Test_Get_MissingIsNotFound(t *testing.T) {
	repo := mysql.NewIncidentRepository(testdb.Open(t))

	_, err := repo.Get(ctx, "nope")

	require.ErrorIs(t, err, apperror.NotFound(""))
}

func Test_Finish_RecordsTheOutcomeOnce(t *testing.T) {
	repo := mysql.NewIncidentRepository(testdb.Open(t))
	i := incident("i1", "service", at)
	require.NoError(t, repo.Create(ctx, i))
	ended := at.Add(time.Minute)
	i.Status, i.Report, i.Actions, i.EndedAt = entities.Fixed, "restarted it", []string{"restart"}, &ended

	first := repo.Finish(ctx, i)
	second := repo.Finish(ctx, i)
	got, _ := repo.Get(ctx, "i1")

	require.NoError(t, first)
	require.ErrorIs(t, second, apperror.Conflict(""))
	require.Equal(t, i, got)
}

func Test_List_NewestFirstFilteredAndPaged(t *testing.T) {
	repo := mysql.NewIncidentRepository(testdb.Open(t))
	for n, serviceID := range []string{"a", "a", "b"} {
		require.NoError(t, repo.Create(ctx, incident(string(rune('1'+n)), serviceID, at.Add(time.Duration(n)*time.Minute))))
	}

	all, _ := repo.List(ctx, entities.Filter{AllServices: true, Limit: 10})
	onlyA, _ := repo.List(ctx, entities.Filter{ServiceIDs: []string{"a"}, Limit: 10})
	older, _ := repo.List(ctx, entities.Filter{AllServices: true, Before: &all[0].StartedAt, BeforeID: all[0].ID, Limit: 10})
	done, _ := repo.List(ctx, entities.Filter{AllServices: true, Status: entities.Fixed, Limit: 10})

	require.Equal(t, []string{"3", "2", "1"}, ids(all))
	require.Equal(t, []string{"2", "1"}, ids(onlyA))
	require.Equal(t, []string{"2", "1"}, ids(older))
	require.Empty(t, done)
}

func ids(list []entities.Incident) []string {
	result := make([]string, 0, len(list))
	for _, i := range list {
		result = append(result, i.ID)
	}
	return result
}
