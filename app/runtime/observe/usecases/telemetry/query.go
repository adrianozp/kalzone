package telemetry

import (
	"context"
	"net/url"
	"slices"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

type PrometheusUpstream interface {
	Prometheus(ctx context.Context, path string, form url.Values) (entities.TelemetryAnswer, error)
}

type VisibleQueues interface {
	VisibleQueueIDs(ctx context.Context, a actor.Actor) ([]string, error)
}

type MetricsQuery struct {
	Query string
	Time  string
	Start string
	End   string
	Step  string
}

type QueryUsecase struct {
	catalog    Catalog
	directory  Directory
	queues     VisibleQueues
	prometheus PrometheusUpstream
	tempo      Tempo
}

func NewQueryUsecase(catalog Catalog, directory Directory, queues VisibleQueues, prometheus PrometheusUpstream, tempo Tempo) QueryUsecase {
	return QueryUsecase{catalog: catalog, directory: directory, queues: queues, prometheus: prometheus, tempo: tempo}
}

func (u QueryUsecase) Metrics(ctx context.Context, a actor.Actor, q MetricsQuery) (entities.TelemetryAnswer, error) {
	s, err := u.visibleScope(ctx, a)
	if err != nil {
		return entities.TelemetryAnswer{}, err
	}
	path, form, err := metricsForm(q)
	if err != nil {
		return entities.TelemetryAnswer{}, err
	}
	if err := scopeQueryParam(form, s); err != nil {
		return entities.TelemetryAnswer{}, err
	}
	return u.prometheus.Prometheus(ctx, path, form)
}

func (u QueryUsecase) visibleScope(ctx context.Context, a actor.Actor) (entities.Scope, error) {
	if err := authz.CanRead(a); err != nil {
		return entities.Scope{}, err
	}
	services, err := u.catalog.Services(ctx)
	if err != nil {
		return entities.Scope{}, err
	}
	queues, err := u.queues.VisibleQueueIDs(ctx, a)
	if err != nil {
		return entities.Scope{}, err
	}
	environments, err := u.directory.Environments(ctx)
	return entities.VisibleScope(visibleServices(a, services), queues, environments), err
}

func visibleServices(a actor.Actor, services []entities.Service) []entities.Service {
	return slices.DeleteFunc(slices.Clone(services), func(svc entities.Service) bool { return !a.Sees(svc.ID) })
}

func scopeQueryParam(form url.Values, s entities.Scope) error {
	query, err := entities.ScopeQuery(form.Get("query"), s)
	if err != nil {
		return apperror.Invalid("the query is not PromQL: " + err.Error()).WithField("query")
	}
	form.Set("query", query)
	return nil
}

func metricsForm(q MetricsQuery) (string, url.Values, error) {
	if q.Query == "" {
		return "", nil, apperror.Invalid("query is required").WithField("query")
	}
	if q.Start == "" && q.End == "" && q.Step == "" {
		return "/api/v1/query", instantForm(q), nil
	}
	if q.Start == "" || q.End == "" || q.Step == "" {
		return "", nil, apperror.Invalid("a range query needs start, end and step together").WithHint("leave all three out for an instant query")
	}
	return "/api/v1/query_range", url.Values{"query": {q.Query}, "start": {q.Start}, "end": {q.End}, "step": {q.Step}}, nil
}

func instantForm(q MetricsQuery) url.Values {
	form := url.Values{"query": {q.Query}}
	if q.Time != "" {
		form.Set("time", q.Time)
	}
	return form
}
