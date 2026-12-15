package telemetry_test

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/adrianozp/kalzone/app/runtime/observe/usecases/telemetry"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/scope"
	"github.com/stretchr/testify/require"
)

type prometheus struct {
	path string
	form url.Values
}

func (p *prometheus) Prometheus(_ context.Context, path string, form url.Values) (entities.TelemetryAnswer, error) {
	p.path, p.form = path, form
	return entities.TelemetryAnswer{Status: 200}, nil
}

type visibleQueues struct{}

func (visibleQueues) VisibleQueueIDs(_ context.Context, a actor.Actor) ([]string, error) {
	if !a.Sees("s-api") {
		return []string{}, nil
	}
	return []string{"q1"}, nil
}

var (
	ana      = actor.Actor{UserID: "ana", Services: []string{"s-api"}, Token: actor.Token{ID: "k1", Scopes: []scope.Scope{scope.Read}}}
	stranger = actor.Actor{UserID: "zed", Token: actor.Token{ID: "k2", Scopes: []scope.Scope{scope.Read}}}
	logsOnly = actor.Actor{UserID: "ana", Services: []string{"s-api"}, Token: actor.Token{ID: "k3", Scopes: []scope.Scope{scope.Logs}}}
)

type tempo struct {
	query string
	start time.Time
	end   time.Time
	limit int
	id    string
	reply entities.TelemetryAnswer
	calls int
}

func (t *tempo) TempoSearch(_ context.Context, query string, start, end time.Time, limit int) (entities.TelemetryAnswer, error) {
	t.query, t.start, t.end, t.limit = query, start, end, limit
	t.calls++
	return t.reply, nil
}

func (t *tempo) TempoTrace(_ context.Context, id string) (entities.TelemetryAnswer, error) {
	t.id = id
	t.calls++
	return t.reply, nil
}

func queries() (*prometheus, *tempo, telemetry.QueryUsecase) {
	prom := &prometheus{}
	tp := &tempo{reply: entities.TelemetryAnswer{Status: 200, Body: []byte(`{"traces":[]}`)}}
	return prom, tp, telemetry.NewQueryUsecase(catalog{}, directory{}, visibleQueues{}, prom, tp)
}

func Test_Metrics_ScopesTheQueryToTheServicesTheActorSees(t *testing.T) {
	up, _, q := queries()

	_, err := q.Metrics(ctx, ana, telemetry.MetricsQuery{Query: `container_memory_working_set_bytes{name="other-prod-blue"}`})

	require.NoError(t, err)
	require.Equal(t, "/api/v1/query", up.path)
	require.Equal(t, `container_memory_working_set_bytes{name="other-prod-blue",name=~"(?:api)-(?:dev|prod)-(?:blue|green)"}`, up.form.Get("query"))
}

func Test_Metrics_ScopesQueueSeriesToTheQueuesTheActorSees(t *testing.T) {
	up, _, q := queries()

	_, err := q.Metrics(ctx, ana, telemetry.MetricsQuery{Query: `platform_queue_depth`})

	require.NoError(t, err)
	require.Equal(t, `platform_queue_depth{queue_id=~"(?:q1)"}`, up.form.Get("query"))
}

func Test_Metrics_RunsARangeQueryWhenStartEndAndStepAreGiven(t *testing.T) {
	up, _, q := queries()

	_, err := q.Metrics(ctx, ana, telemetry.MetricsQuery{Query: "up", Start: "1", End: "2", Step: "15s"})

	require.NoError(t, err)
	require.Equal(t, "/api/v1/query_range", up.path)
	require.Equal(t, url.Values{"start": {"1"}, "end": {"2"}, "step": {"15s"}}, url.Values{"start": {up.form.Get("start")}, "end": {up.form.Get("end")}, "step": {up.form.Get("step")}})
}

func Test_Metrics_RefusesAHalfGivenRangeAndAMissingQuery(t *testing.T) {
	_, _, q := queries()

	_, half := q.Metrics(ctx, ana, telemetry.MetricsQuery{Query: "up", Start: "1"})
	_, none := q.Metrics(ctx, ana, telemetry.MetricsQuery{})

	require.Equal(t, apperror.CodeInvalidInput, apperror.CodeOf(half))
	require.Equal(t, apperror.CodeInvalidInput, apperror.CodeOf(none))
}

func Test_Metrics_RefusesATokenWithoutTheReadScopeAndSendsNothing(t *testing.T) {
	up, _, q := queries()

	_, err := q.Metrics(ctx, logsOnly, telemetry.MetricsQuery{Query: "up"})

	require.Equal(t, apperror.CodeMissingScope, apperror.CodeOf(err))
	require.Empty(t, up.path)
}

func Test_Metrics_ReadsNothingForSomeoneWithoutARole(t *testing.T) {
	up, _, q := queries()

	_, err := q.Metrics(ctx, stranger, telemetry.MetricsQuery{Query: `container_memory_working_set_bytes`})

	require.NoError(t, err)
	require.Equal(t, `container_memory_working_set_bytes{kalzone_out_of_scope="true"}`, up.form.Get("query"))
}

func Test_Metrics_PinsEveryUnscopedFamilyAndNameRegexToTheOutOfScopeMatcher(t *testing.T) {
	for _, query := range []string{`{__name__=~".+"}`, `node_cpu_seconds_total`, `up`} {
		up, _, q := queries()

		_, err := q.Metrics(ctx, ana, telemetry.MetricsQuery{Query: query})

		require.NoError(t, err, query)
		require.Contains(t, up.form.Get("query"), `kalzone_out_of_scope="true"`, query)
	}
}
