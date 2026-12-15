package upstream

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/config"
)

const answerLimit = 64 << 20

var errUnreachable = apperror.New(apperror.CodeUpstream, "the telemetry store did not answer").WithHint("try again in a minute")

type Client struct {
	prometheus string
	loki       string
	tempo      string
	http       *http.Client
}

func NewClient(cfg config.Config) Client {
	return Client{
		prometheus: strings.TrimRight(cfg.Telemetry.PrometheusURL, "/"), loki: strings.TrimRight(cfg.Telemetry.LokiURL, "/"),
		tempo: strings.TrimRight(cfg.Telemetry.TempoURL, "/"),
		http:  &http.Client{Timeout: 60 * time.Second},
	}
}

func (c Client) Prometheus(ctx context.Context, path string, form url.Values) (entities.TelemetryAnswer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.prometheus+path, strings.NewReader(form.Encode()))
	if err != nil {
		return entities.TelemetryAnswer{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(req)
}

func (c Client) Loki(ctx context.Context, call entities.LokiCall) (entities.TelemetryAnswer, error) {
	target := c.loki + call.Path
	if call.RawQuery != "" {
		target += "?" + call.RawQuery
	}
	req, err := http.NewRequestWithContext(ctx, call.Method, target, bytes.NewReader(call.Body))
	if err != nil {
		return entities.TelemetryAnswer{}, err
	}
	if call.ContentType != "" {
		req.Header.Set("Content-Type", call.ContentType)
	}
	req.Header.Set("X-Scope-OrgID", strings.Join(call.Tenants, "|"))
	return c.do(req)
}

func (c Client) TempoSearch(ctx context.Context, query string, start, end time.Time, limit int) (entities.TelemetryAnswer, error) {
	params := url.Values{"q": {query}, "start": {strconv.FormatInt(start.Unix(), 10)}, "end": {strconv.FormatInt(end.Unix(), 10)}, "limit": {strconv.Itoa(limit)}}
	return c.tempoGet(ctx, "/api/search?"+params.Encode())
}

func (c Client) TempoTrace(ctx context.Context, id string) (entities.TelemetryAnswer, error) {
	return c.tempoGet(ctx, "/api/traces/"+url.PathEscape(id))
}

func (c Client) tempoGet(ctx context.Context, pathAndQuery string) (entities.TelemetryAnswer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.tempo+pathAndQuery, nil)
	if err != nil {
		return entities.TelemetryAnswer{}, err
	}
	req.Header.Set("Accept", "application/json")
	return c.do(req)
}

func (c Client) do(req *http.Request) (entities.TelemetryAnswer, error) {
	resp, err := c.http.Do(req)
	if err != nil {
		return entities.TelemetryAnswer{}, errUnreachable.WithDetails(map[string]any{"cause": err.Error()})
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, answerLimit))
	if err != nil {
		return entities.TelemetryAnswer{}, errUnreachable.WithDetails(map[string]any{"cause": err.Error()})
	}
	return entities.TelemetryAnswer{Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Body: body}, nil
}
