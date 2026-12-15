package telemetry_test

import (
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/adrianozp/kalzone/app/runtime/observe/usecases/telemetry"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/clock"
	"github.com/stretchr/testify/require"
)

func search(t *testing.T, f telemetry.TraceSearch) (*tempo, error) {
	t.Helper()
	_, tp, q := queries()
	_, err := q.SearchTraces(ctx, ana, f)
	return tp, err
}

func Test_SearchTraces_BuildsTraceQLForEachFilterCombination(t *testing.T) {
	cases := map[string]telemetry.TraceSearch{
		`{ resource.service.name =~ "^(?:api-dev|api-prod)$" } | select(status, name, resource.service.name)`:                                     {},
		`{ resource.service.name = "api-prod" } | select(status, name, resource.service.name)`:                                                    {Service: "api", Env: "prod"},
		`{ resource.service.name =~ "^(?:api-dev|api-prod)$" && duration > 800ms } | select(status, name, resource.service.name)`:                 {MinDurationMS: 800},
		`{ resource.service.name = "api-dev" && status = error } | select(status, name, resource.service.name)`:                                   {Env: "dev", ErrorsOnly: true},
		`{ resource.service.name =~ "^(?:api-dev|api-prod)$" && duration > 5ms && status = error } | select(status, name, resource.service.name)`: {Service: "api", MinDurationMS: 5, ErrorsOnly: true},
	}
	for want, filter := range cases {
		tp, err := search(t, filter)

		require.NoError(t, err, want)
		require.Equal(t, want, tp.query)
		require.Equal(t, 20, tp.limit)
	}
}

func Test_SearchTraces_ReadsTheLastFifteenMinutesByDefaultAndTheGivenWindow(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	clock.WithTime(now)
	t.Cleanup(func() { clock.Clock = nil })

	byDefault, _ := search(t, telemetry.TraceSearch{})
	custom, _ := search(t, telemetry.TraceSearch{Since: "2h"})

	require.Equal(t, now.Add(-15*time.Minute), byDefault.start)
	require.Equal(t, now, byDefault.end)
	require.Equal(t, now.Add(-2*time.Hour), custom.start)
}

func Test_SearchTraces_RefusesAServiceWithoutARoleWithoutAsking(t *testing.T) {
	tp, err := search(t, telemetry.TraceSearch{Service: "other"})

	require.Equal(t, apperror.CodeForbidden, apperror.CodeOf(err))
	require.Zero(t, tp.calls)
}

func Test_SearchTraces_RefusesInputThatCouldBecomeTraceQL(t *testing.T) {
	for _, filter := range []telemetry.TraceSearch{
		{Service: `api" } | { true`}, {Env: `prod" || true`}, {Since: "48h"}, {Since: "0s"}, {Since: "soon"}, {MinDurationMS: -1},
	} {
		tp, err := search(t, filter)

		require.Error(t, err, filter)
		require.Zero(t, tp.calls)
	}
}

const withSpanSets = `{"traces":[
 {"traceID":"abc","rootServiceName":"api-prod","rootTraceName":"GET /","startTimeUnixNano":"1700000000000000000","durationMs":420,
  "spanSet":{"spans":[{"attributes":[{"key":"status","value":{"stringValue":"unset"}}]}]}},
 {"traceID":"def","rootServiceName":"api-prod","rootTraceName":"POST /","startTimeUnixNano":"1700000000000000000","durationMs":10,
  "spanSets":[{"spans":[{"attributes":[{"key":"status","value":{"stringValue":"unset"}}]}]},{"spans":[{"attributes":[{"key":"status","value":{"stringValue":"error"}}]}]}]}]}`

func Test_SearchTraces_FlagsATraceWhenAnyMatchedSpanErrored(t *testing.T) {
	_, tp, q := queries()
	tp.reply.Body = []byte(withSpanSets)

	found, err := q.SearchTraces(ctx, ana, telemetry.TraceSearch{})

	require.NoError(t, err)
	require.Equal(t, entities.TraceSummary{TraceID: "abc", RootService: "api-prod", RootName: "GET /", Start: time.Unix(1_700_000_000, 0).UTC(), DurationMS: 420}, found[0])
	require.True(t, found[1].Error)
}

func Test_SearchTraces_ATokenWithoutReadNeverReachesTheTraceStore(t *testing.T) {
	_, tp, q := queries()

	_, err := q.SearchTraces(ctx, logsOnly, telemetry.TraceSearch{})

	require.Equal(t, apperror.CodeMissingScope, apperror.CodeOf(err))
	require.Zero(t, tp.calls)
}

func Test_SearchTraces_FindsNothingWithoutAskingForSomeoneWithoutARole(t *testing.T) {
	_, tp, q := queries()

	found, err := q.SearchTraces(ctx, stranger, telemetry.TraceSearch{})

	require.NoError(t, err)
	require.Empty(t, found)
	require.Zero(t, tp.calls)
}

const foreignAndOwn = `{"batches":[
 {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"api-prod"}}]},"scopeSpans":[{"spans":[{"name":"mine","startTimeUnixNano":"1","endTimeUnixNano":"2"}]}]},
 {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"other-prod"}}]},"scopeSpans":[{"spans":[{"name":"theirs","startTimeUnixNano":"1","endTimeUnixNano":"2"}]}]},
 {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"traefik"}}]},"scopeSpans":[{"spans":[{"name":"edge","startTimeUnixNano":"1","endTimeUnixNano":"2"}]}]}]}`

func Test_GetTrace_DropsSpansOfServicesWithoutARole(t *testing.T) {
	_, tp, q := queries()
	tp.reply.Body = []byte(foreignAndOwn)

	spans, err := q.GetTrace(ctx, ana, "ABC123")

	require.NoError(t, err)
	require.Equal(t, "ABC123", tp.id)
	require.Len(t, spans, 1)
	require.Equal(t, "mine", spans[0].Name)
}

func Test_GetTrace_IsNotFoundWhenNoSpanIsVisibleOrTempoHasNone(t *testing.T) {
	_, tp, q := queries()
	tp.reply.Body = []byte(foreignAndOwn)

	_, foreign := q.GetTrace(ctx, stranger, "abc")
	tp.reply = entities.TelemetryAnswer{Status: 404}
	_, missing := q.GetTrace(ctx, ana, "abc")

	require.Equal(t, apperror.CodeNotFound, apperror.CodeOf(foreign))
	require.Equal(t, apperror.CodeNotFound, apperror.CodeOf(missing))
}

func Test_GetTrace_RefusesAnIdThatIsNotHex(t *testing.T) {
	_, tp, q := queries()

	_, err := q.GetTrace(ctx, ana, "../../api/echo")

	require.Equal(t, apperror.CodeInvalidInput, apperror.CodeOf(err))
	require.Zero(t, tp.calls)
}

const foreignRoot = `{"traces":[
 {"traceID":"t1","rootServiceName":"other-prod","rootTraceName":"POST /secret-route","startTimeUnixNano":"1700000000000000000","durationMs":50,
  "spanSet":{"spans":[
   {"startTimeUnixNano":"1700000000020000000","attributes":[{"key":"name","value":{"stringValue":"later"}},{"key":"resource.service.name","value":{"stringValue":"api-prod"}}]},
   {"startTimeUnixNano":"1700000000010000000","attributes":[{"key":"name","value":{"stringValue":"GET /orders"}},{"key":"resource.service.name","value":{"stringValue":"api-prod"}}]}]}},
 {"traceID":"t2","rootServiceName":"traefik","rootTraceName":"edge","startTimeUnixNano":"1700000000000000000","durationMs":5},
 {"traceID":"t3","rootServiceName":"api-dev","rootTraceName":"own root","startTimeUnixNano":"1700000000000000000","durationMs":5}]}`

func Test_SearchTraces_NeverShowsTheRootServiceOrSpanNameOfAServiceWithoutARole(t *testing.T) {
	_, tp, q := queries()
	tp.reply.Body = []byte(foreignRoot)

	found, err := q.SearchTraces(ctx, ana, telemetry.TraceSearch{})

	require.NoError(t, err)
	require.Equal(t, "api-prod", found[0].RootService)
	require.Equal(t, "GET /orders", found[0].RootName)
	require.Empty(t, found[1].RootService)
	require.Empty(t, found[1].RootName)
	require.Equal(t, "api-dev", found[2].RootService)
	require.Equal(t, "own root", found[2].RootName)
}
