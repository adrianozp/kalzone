package tests

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/klzn-labs/kalzone/internal/integration"
	"github.com/stretchr/testify/require"
)

const placesAndForeignTrace = `{"batches":[
 {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"places-api-prod"}}]},"scopeSpans":[{"spans":[{"name":"GET /places","startTimeUnixNano":"1700000000000000000","endTimeUnixNano":"1700000000300000000","status":{"code":"STATUS_CODE_ERROR"}}]}]},
 {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"reviews-api-prod"}}]},"scopeSpans":[{"spans":[{"name":"hidden","startTimeUnixNano":"1","endTimeUnixNano":"2"}]}]}]}`

const searchAnswer = `{"traces":[{"traceID":"abc123","rootServiceName":"places-api-prod","rootTraceName":"GET /places","startTimeUnixNano":"1700000000000000000","durationMs":300,
 "spanSet":{"spans":[{"attributes":[{"key":"status","value":{"stringValue":"error"}}]}]}}]}`

func reader(t *testing.T, s *integration.Suite, p people) *integration.Client {
	t.Helper()
	return agentFor(t, s, p.bob, tokenBody("reader", "read"))
}

type searchResult struct {
	Items []struct {
		TraceID     string `json:"trace_id"`
		RootService string `json:"root_service"`
		DurationMS  int    `json:"duration_ms"`
		Error       bool   `json:"error"`
	} `json:"items"`
}

func Test_QueryMetrics_ScopesTheQueryToTheWorkloadsTheOwnerHasARoleOn(t *testing.T) {
	s, p := setupPlaces(t)
	body := map[string]string{"query": `traces_span_metrics_calls_total{service_name="reviews-api-prod"}`}

	answer := reader(t, s, p).Do(t, http.MethodPost, "/api/v1/metrics/query", body)

	require.Equal(t, http.StatusOK, answer.Status, answer.Body)
	received := s.Telemetry.Received()
	require.Equal(t, "/api/v1/query", received[0].Path)
	require.Equal(t, `traces_span_metrics_calls_total{service_name="reviews-api-prod",service_name=~"(?:places-api)-(?:dev|prod)"}`, received[0].Form.Get("query"))
}

func Test_QueryMetrics_RefusesATokenWithoutRead(t *testing.T) {
	s, p := setupPlaces(t)
	logsOnly := agentFor(t, s, p.bob, tokenBody("logger", "logs"))

	unscoped := logsOnly.Do(t, http.MethodPost, "/api/v1/metrics/query", map[string]string{"query": "up"})

	require.Equal(t, http.StatusForbidden, unscoped.Status, unscoped.Body)
	require.Contains(t, unscoped.Body, "err_missing_scope")
	require.Empty(t, s.Telemetry.Received())
}

func Test_SearchTraces_AsksTempoForExactlyTheVisibleFilteredTraceQL(t *testing.T) {
	s, p := setupPlaces(t)
	s.Telemetry.Answer("/tempo-root/api/search", searchAnswer)
	var found searchResult

	reader(t, s, p).MustJSON(t, http.MethodGet, "/api/v1/traces?service=places-api&env=prod&min_duration_ms=200&errors_only=true&since=1h", nil, http.StatusOK, &found)

	received := s.Telemetry.Received()
	require.Equal(t, "/tempo-root/api/search", received[0].Path)
	require.Equal(t, `{ resource.service.name = "places-api-prod" && duration > 200ms && status = error } | select(status, name, resource.service.name)`, received[0].Form.Get("q"))
	require.Equal(t, "20", received[0].Form.Get("limit"))
	require.Len(t, found.Items, 1)
	require.Equal(t, "abc123", found.Items[0].TraceID)
	require.Equal(t, 300, found.Items[0].DurationMS)
	require.True(t, found.Items[0].Error)
}

func Test_SearchTraces_RefusesAServiceWithoutARoleAndQuotesNothingFromTheUser(t *testing.T) {
	s, p := setupPlaces(t)
	agent := reader(t, s, p)
	injected := url.QueryEscape(`places-api" } | { true`)

	foreign := agent.Do(t, http.MethodGet, "/api/v1/traces?service=reviews-api", nil)
	hostile := agent.Do(t, http.MethodGet, "/api/v1/traces?service="+injected, nil)

	require.Equal(t, http.StatusForbidden, foreign.Status, foreign.Body)
	require.Equal(t, http.StatusForbidden, hostile.Status, hostile.Body)
	require.Empty(t, s.Telemetry.Received())
}

func Test_GetTrace_ShowsOnlyTheSpansOfServicesTheOwnerHasARoleOn(t *testing.T) {
	s, p := setupPlaces(t)
	s.Telemetry.Answer("/tempo-root/api/traces/abc123", placesAndForeignTrace)
	var trace struct {
		Spans []struct {
			Service    string  `json:"service"`
			Name       string  `json:"name"`
			DurationMS float64 `json:"duration_ms"`
			Status     string  `json:"status"`
		} `json:"spans"`
	}

	reader(t, s, p).MustJSON(t, http.MethodGet, "/api/v1/traces/abc123", nil, http.StatusOK, &trace)

	require.Len(t, trace.Spans, 1)
	require.Equal(t, "places-api-prod", trace.Spans[0].Service)
	require.Equal(t, 300.0, trace.Spans[0].DurationMS)
	require.Equal(t, "error", trace.Spans[0].Status)
}

func Test_GetTrace_IsNotFoundForSomeoneWithoutARole(t *testing.T) {
	s, p := setupPlaces(t)
	s.Telemetry.Answer("/tempo-root/api/traces/abc123", placesAndForeignTrace)
	outsider := agentFor(t, s, p.eve, tokenBody("outsider", "read"))

	answer := outsider.Do(t, http.MethodGet, "/api/v1/traces/abc123", nil)

	require.Equal(t, http.StatusNotFound, answer.Status, answer.Body)
}

func Test_QueryMetrics_ReadsNoSeriesForSomeoneWithoutARole(t *testing.T) {
	s, p := setupPlaces(t)
	outsider := agentFor(t, s, p.eve, tokenBody("outsider", "read"))

	answer := outsider.Do(t, http.MethodPost, "/api/v1/metrics/query", map[string]string{"query": "container_memory_working_set_bytes"})

	require.Equal(t, http.StatusOK, answer.Status, answer.Body)
	require.Equal(t, `container_memory_working_set_bytes{kalzone_out_of_scope="true"}`, s.Telemetry.Received()[0].Form.Get("query"))
}

func Test_QueryMetrics_AFamilyWithoutARuleAndANameRegexReachNoForeignSeries(t *testing.T) {
	s, p := setupPlaces(t)
	agent := reader(t, s, p)

	for _, query := range []string{`{__name__=~".+"}`, `node_cpu_seconds_total`} {
		answer := agent.Do(t, http.MethodPost, "/api/v1/metrics/query", map[string]string{"query": query})
		require.Equal(t, http.StatusOK, answer.Status, answer.Body)
	}

	for _, received := range s.Telemetry.Received() {
		require.Contains(t, received.Form.Get("query"), `kalzone_out_of_scope="true"`)
	}
}
