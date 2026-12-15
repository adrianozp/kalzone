package telemetry

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	telemetryUsecase "github.com/adrianozp/kalzone/app/runtime/observe/usecases/telemetry"
	"github.com/adrianozp/kalzone/internal/apispec"
	"github.com/adrianozp/kalzone/internal/httperror"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/internal/requestctx"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/scope"
	"github.com/gin-gonic/gin"
)

type Queries interface {
	Metrics(ctx context.Context, a actor.Actor, q telemetryUsecase.MetricsQuery) (entities.TelemetryAnswer, error)
	SearchTraces(ctx context.Context, a actor.Actor, f telemetryUsecase.TraceSearch) ([]entities.TraceSummary, error)
	GetTrace(ctx context.Context, a actor.Actor, id string) ([]entities.Span, error)
}

type QueriesHandler struct {
	queries Queries
}

func NewQueriesHandler(queries Queries) QueriesHandler {
	return QueriesHandler{queries: queries}
}

type metricsBody struct {
	Query string `json:"query" required:"true" description:"a PromQL expression; it is limited to the series of services you have a role on"`
	Time  string `json:"time,omitempty" description:"evaluation time for an instant query, RFC3339 or unix seconds"`
	Start string `json:"start,omitempty" description:"range start; with end and step makes a range query"`
	End   string `json:"end,omitempty" description:"range end"`
	Step  string `json:"step,omitempty" description:"range resolution, such as 30s"`
}

type metricsAnswerDTO struct {
	Status string         `json:"status" enum:"success,error"`
	Data   map[string]any `json:"data,omitempty" description:"the Prometheus result exactly as Prometheus returned it"`
}

type searchTracesParams struct {
	Service       string `query:"service" description:"only this service slug; every service you have a role on by default"`
	Env           string `query:"env" description:"only this environment; every environment by default"`
	Since         string `query:"since" description:"how far back, as a duration above 0 and at most 24h; 15m by default"`
	MinDurationMS int    `query:"min_duration_ms" minimum:"0" description:"only traces longer than this many milliseconds"`
	ErrorsOnly    bool   `query:"errors_only" description:"only traces with an error span"`
}

type traceParams struct {
	ID string `path:"id" description:"the trace id, 1 to 32 hex digits"`
}

type traceSummaryDTO struct {
	TraceID     string    `json:"trace_id"`
	RootService string    `json:"root_service"`
	RootName    string    `json:"root_name"`
	Start       time.Time `json:"start"`
	DurationMS  int64     `json:"duration_ms"`
	Error       bool      `json:"error"`
}

type spanDTO struct {
	Service    string         `json:"service"`
	Name       string         `json:"name"`
	Start      time.Time      `json:"start"`
	DurationMS float64        `json:"duration_ms"`
	Status     string         `json:"status" enum:"ok,error,unset"`
	Attributes map[string]any `json:"attributes"`
}

type traceDTO struct {
	Spans []spanDTO `json:"spans"`
}

func RegisterQueriesRoutes(api httpserver.API, h QueriesHandler) {
	api.Handle(
		apispec.Operation{
			ID: "queryMetrics", Method: http.MethodPost, Path: "/metrics/query",
			Summary: "Run a PromQL query over the metrics of the services you have a role on, including span metrics such as traces_span_metrics_calls_total by service_name; an instant query, or a range query with start, end and step",
			Scope:   scope.Read, Body: metricsBody{}, Status: http.StatusOK, Response: metricsAnswerDTO{}, Handler: h.QueryMetrics,
		},
		apispec.Operation{
			ID: "searchTraces", Method: http.MethodGet, Path: "/traces",
			Summary: "Search the recent traces of the services you have a role on by service, environment, minimum duration or errors; at most 20, services are named <slug>-<env> in traces",
			Scope:   scope.Read, Params: searchTracesParams{}, Status: http.StatusOK, Response: apispec.Page[traceSummaryDTO]{}, Handler: h.SearchTraces,
		},
		apispec.Operation{
			ID: "getTrace", Method: http.MethodGet, Path: "/traces/:id",
			Summary: "Show the spans of one trace that belong to services you have a role on",
			Scope:   scope.Read, Params: traceParams{}, Status: http.StatusOK, Response: traceDTO{}, Handler: h.GetTrace,
		},
	)
}

func (h QueriesHandler) QueryMetrics(c *gin.Context) {
	var body metricsBody
	if !httperror.BindStrict(c, &body) {
		return
	}
	q := telemetryUsecase.MetricsQuery{Query: body.Query, Time: body.Time, Start: body.Start, End: body.End, Step: body.Step}
	answer, err := h.queries.Metrics(c.Request.Context(), requestctx.ActorFrom(c), q)
	respond(c, answer, err)
}

func (h QueriesHandler) SearchTraces(c *gin.Context) {
	f, err := parseTraceSearch(c)
	if err != nil {
		httperror.Abort(c, err)
		return
	}
	found, err := h.queries.SearchTraces(c.Request.Context(), requestctx.ActorFrom(c), f)
	apispec.Respond(c, http.StatusOK, toSummaryPage(found), err)
}

func (h QueriesHandler) GetTrace(c *gin.Context) {
	spans, err := h.queries.GetTrace(c.Request.Context(), requestctx.ActorFrom(c), c.Param("id"))
	apispec.Respond(c, http.StatusOK, toTraceDTO(spans), err)
}

func parseTraceSearch(c *gin.Context) (telemetryUsecase.TraceSearch, error) {
	f := telemetryUsecase.TraceSearch{Service: c.Query("service"), Env: c.Query("env"), Since: c.Query("since")}
	var err error
	if text := c.Query("min_duration_ms"); text != "" {
		f.MinDurationMS, err = strconv.Atoi(text)
	}
	if err != nil {
		return f, apperror.Invalid("min_duration_ms must be a whole number").WithField("min_duration_ms")
	}
	if text := c.Query("errors_only"); text != "" {
		f.ErrorsOnly, err = strconv.ParseBool(text)
	}
	if err != nil {
		return f, apperror.Invalid("errors_only must be true or false").WithField("errors_only")
	}
	return f, nil
}

func toSummaryPage(found []entities.TraceSummary) apispec.Page[traceSummaryDTO] {
	items := make([]traceSummaryDTO, 0, len(found))
	for _, t := range found {
		items = append(items, traceSummaryDTO{
			TraceID: t.TraceID, RootService: t.RootService, RootName: t.RootName,
			Start: t.Start, DurationMS: t.DurationMS, Error: t.Error,
		})
	}
	return apispec.Page[traceSummaryDTO]{Items: items}
}

func toTraceDTO(spans []entities.Span) traceDTO {
	dto := traceDTO{Spans: make([]spanDTO, 0, len(spans))}
	for _, s := range spans {
		dto.Spans = append(dto.Spans, spanDTO{
			Service: s.Service, Name: s.Name, Start: s.Start, DurationMS: s.DurationMS, Status: s.Status, Attributes: s.Attributes,
		})
	}
	return dto
}
