package entities_test

import (
	"testing"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/stretchr/testify/require"
)

var visible = entities.Scope{
	Services: []string{"api", "web.v2"}, Environments: []string{"dev", "prod"},
	MySQLUsers: []string{"api_prod"}, Schemas: []string{"api"},
}

func scoped(t *testing.T, query string, s entities.Scope) string {
	t.Helper()
	out, err := entities.ScopeQuery(query, s)
	require.NoError(t, err)
	return out
}

func Test_ScopeQuery_LimitsTraefikAndContainerSeriesToTheVisibleDeployments(t *testing.T) {
	traefik := scoped(t, `sum(rate(traefik_service_requests_total{code=~"5.."}[5m]))`, visible)
	memory := scoped(t, `container_memory_working_set_bytes`, visible)

	require.Equal(t, `sum(rate(traefik_service_requests_total{code=~"5..",service=~"(?:api|web\\.v2)-(?:dev|prod)-(?:blue|green)@file"}[5m]))`, traefik)
	require.Equal(t, `container_memory_working_set_bytes{name=~"(?:api|web\\.v2)-(?:dev|prod)-(?:blue|green)"}`, memory)
}

func Test_ScopeQuery_LimitsEverySelectorOnBothSidesOfAJoin(t *testing.T) {
	query := scoped(t, `sum(mysql_info_schema_processlist_processes_by_user and on(mysql_user) kalzone_database_attachment{service="api"})`, visible)

	require.Contains(t, query, `mysql_info_schema_processlist_processes_by_user{mysql_user=~"(?:api_prod)"}`)
	require.Contains(t, query, `kalzone_database_attachment{service="api",service=~"(?:api|web\\.v2)"}`)
}

func Test_ScopeQuery_LimitsQueueSeriesToTheVisibleQueues(t *testing.T) {
	require.Equal(t, `platform_queue_depth{queue_id=~"(?:q1)"}`, scoped(t, `platform_queue_depth`, entities.Scope{Queues: []string{"q1"}}))
	require.Contains(t, scoped(t, `platform_queue_depth`, visible), "kalzone_out_of_scope")
}

func Test_ScopeQuery_LimitsStatementsBySchemaAndLeavesServerWideCountersAlone(t *testing.T) {
	require.Equal(t, `mysql_perf_schema_events_statements_total{schema=~"(?:api)"}`, scoped(t, `mysql_perf_schema_events_statements_total`, visible))
	require.Equal(t, `mysql_global_status_threads_connected`, scoped(t, `mysql_global_status_threads_connected`, visible))
}

func Test_ScopeQuery_LetsTheSharedDatabaseContainerThrough(t *testing.T) {
	query := `rate(container_cpu_usage_seconds_total{name=~"(kalzone|plateful)-mysql-1"}[5m])`

	require.Equal(t, query, scoped(t, query, visible))
}

func Test_ScopeQuery_EmptiesSelectorsWithoutAKnownMetricName(t *testing.T) {
	require.Equal(t, `{kalzone_out_of_scope="true",service=~".+"}`, scoped(t, `{service=~".+"}`, visible))
	require.Equal(t, `{__name__=~"traefik.*",kalzone_out_of_scope="true"}`, scoped(t, `{__name__=~"traefik.*"}`, visible))
	require.Equal(t, `up{kalzone_out_of_scope="true"}`, scoped(t, `up`, visible))
}

func Test_ScopeQuery_EmptiesEverythingWhenNoServiceIsVisible(t *testing.T) {
	query := scoped(t, `traefik_service_requests_total`, entities.Scope{Environments: []string{"dev"}})

	require.Equal(t, `traefik_service_requests_total{kalzone_out_of_scope="true"}`, query)
}

func Test_ScopeQuery_RejectsWhatIsNotPromQL(t *testing.T) {
	_, err := entities.ScopeQuery(`sum(`, visible)

	require.Error(t, err)
}

func Test_VisibleScope_TakesEachDatabaseOnceAndTheGivenQueues(t *testing.T) {
	services := []entities.Service{
		{Slug: "api", Databases: []entities.Database{{Schema: "shop", User: "api_dev"}, {Schema: "shop", User: "api_prod"}}},
		{Slug: "worker", Databases: []entities.Database{{Schema: "shop", User: "api_prod"}}},
	}

	s := entities.VisibleScope(services, []string{"q1"}, []string{"dev"})

	require.Equal(t, []string{"api", "worker"}, s.Services)
	require.Equal(t, []string{"api_dev", "api_prod"}, s.MySQLUsers)
	require.Equal(t, []string{"shop"}, s.Schemas)
	require.Equal(t, []string{"q1"}, s.Queues)
	require.Equal(t, []string{"dev"}, s.Environments)
}

func Test_ScopeQuery_LimitsSpanMetricsToTheVisibleWorkloads(t *testing.T) {
	query := scoped(t, `sum by (service_name) (rate(traces_span_metrics_calls_total{service_name="traefik"}[5m]))`, visible)

	require.Contains(t, query, `service_name="traefik"`)
	require.Contains(t, query, `service_name=~"(?:api|web\\.v2)-(?:dev|prod)"`)
}

func Test_ScopeQuery_SpanMetricsReadNothingWhenNoServiceIsVisible(t *testing.T) {
	query := scoped(t, `traces_span_metrics_calls_total`, entities.Scope{Environments: []string{"dev"}})

	require.Equal(t, `traces_span_metrics_calls_total{kalzone_out_of_scope="true"}`, query)
}
