package telemetry

import (
	"context"
	"regexp"
	"slices"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/clock"
)

const (
	defaultSince = 15 * time.Minute
	longestSince = 24 * time.Hour
	searchLimit  = 20
)

var (
	errSince      = apperror.Invalid("since must be a duration above 0 and at most 24h, such as 15m or 2h").WithField("since")
	errMinMS      = apperror.Invalid("min_duration_ms must be 0 or more").WithField("min_duration_ms")
	errTraceID    = apperror.Invalid("the trace id must be 1 to 32 hex digits").WithField("id")
	errNoTrace    = apperror.NotFound("no span of this trace belongs to a service you have a role on")
	errNoService  = apperror.Forbidden("you have no role on this service")
	errNoEnv      = apperror.Forbidden("this environment is not one of the platform's environments")
	errTempoReply = apperror.New(apperror.CodeUpstream, "the trace store gave an answer that could not be read")
	traceIDFormat = regexp.MustCompile(`^[0-9a-fA-F]{1,32}$`)
)

type Tempo interface {
	TempoSearch(ctx context.Context, query string, start, end time.Time, limit int) (entities.TelemetryAnswer, error)
	TempoTrace(ctx context.Context, id string) (entities.TelemetryAnswer, error)
}

type TraceSearch struct {
	Service       string
	Env           string
	Since         string
	MinDurationMS int
	ErrorsOnly    bool
}

func (u QueryUsecase) SearchTraces(ctx context.Context, a actor.Actor, f TraceSearch) ([]entities.TraceSummary, error) {
	s, err := u.visibleScope(ctx, a)
	if err != nil {
		return nil, err
	}
	since, workloads, err := searchWindow(s, f)
	if err != nil || len(workloads) == 0 {
		return []entities.TraceSummary{}, err
	}
	end := clock.Now()
	answer, err := u.tempo.TempoSearch(ctx, entities.TraceQL(workloads, f.MinDurationMS, f.ErrorsOnly), end.Add(-since), end, searchLimit)
	if err != nil {
		return nil, err
	}
	return summaries(answer, workloadSet(s))
}

func searchWindow(s entities.Scope, f TraceSearch) (time.Duration, []string, error) {
	since, err := parseSince(f.Since)
	if err != nil {
		return 0, nil, err
	}
	if f.MinDurationMS < 0 {
		return 0, nil, errMinMS
	}
	workloads, err := workloadNames(s, f.Service, f.Env)
	return since, workloads, err
}

func parseSince(text string) (time.Duration, error) {
	if text == "" {
		return defaultSince, nil
	}
	since, err := time.ParseDuration(text)
	if err != nil || since <= 0 || since > longestSince {
		return 0, errSince
	}
	return since, nil
}

func workloadNames(s entities.Scope, service, env string) ([]string, error) {
	services, err := narrowed(s.Services, service, errNoService)
	if err != nil {
		return nil, err
	}
	envs, err := narrowed(s.Environments, env, errNoEnv)
	if err != nil {
		return nil, err
	}
	return crossed(services, envs), nil
}

func narrowed(allowed []string, wanted string, refusal error) ([]string, error) {
	if wanted == "" {
		return allowed, nil
	}
	if !slices.Contains(allowed, wanted) {
		return nil, refusal
	}
	return []string{wanted}, nil
}

func crossed(services, envs []string) []string {
	var names []string
	for _, service := range services {
		for _, env := range envs {
			names = append(names, service+"-"+env)
		}
	}
	return names
}

func summaries(answer entities.TelemetryAnswer, workloads map[string]bool) ([]entities.TraceSummary, error) {
	if err := tempoFailure(answer); err != nil {
		return nil, err
	}
	items, err := entities.ParseTraceSummaries(answer.Body, searchLimit, workloads)
	if err != nil {
		return nil, errTempoReply
	}
	return items, nil
}

func (u QueryUsecase) GetTrace(ctx context.Context, a actor.Actor, id string) ([]entities.Span, error) {
	s, err := u.visibleScope(ctx, a)
	if err != nil {
		return nil, err
	}
	if !traceIDFormat.MatchString(id) {
		return nil, errTraceID
	}
	answer, err := u.tempo.TempoTrace(ctx, id)
	if err != nil {
		return nil, err
	}
	return visibleSpans(answer, s)
}

func visibleSpans(answer entities.TelemetryAnswer, s entities.Scope) ([]entities.Span, error) {
	if answer.Status == 404 {
		return nil, errNoTrace
	}
	if err := tempoFailure(answer); err != nil {
		return nil, err
	}
	spans, err := entities.ParseSpans(answer.Body, workloadSet(s))
	if err != nil {
		return nil, errTempoReply
	}
	if len(spans) == 0 {
		return nil, errNoTrace
	}
	return spans, nil
}

func workloadSet(s entities.Scope) map[string]bool {
	set := map[string]bool{}
	for _, name := range crossed(s.Services, s.Environments) {
		set[name] = true
	}
	return set
}

func tempoFailure(answer entities.TelemetryAnswer) error {
	if answer.Status == 200 {
		return nil
	}
	return apperror.New(apperror.CodeUpstream, "the trace store refused the query").WithDetails(map[string]any{"status": answer.Status, "body": string(answer.Body)})
}
