# Diagnostics and telemetry

## Diagnostics

- `GET /api/v1/runtime/:service/:env` (`getRuntime`, scope `read`) shows the live
  container: `state`, `health` and the last health check outputs, `restarts`,
  `exit_code`, `oom_killed`, `image`, `started_at`, and `usage` (CPU millicores and
  memory MB next to the container's limits, from Prometheus; left out when Grafana or
  Prometheus cannot answer). The agent reports every 15s (`AGENT_STATUS_EVERY`);
  `stale: true` means it has not reported for over a minute.
- `GET /api/v1/logs/:service/:env` (`listLogs`) reads both colours' container logs
  from Loki, oldest first: `since` (default `15m`, at most `24h`), `limit` (1-1000,
  default 100, the newest lines in the window), `contains`, `colour`. It needs a
  role on the service or an admin, and on a token both `read` and `logs`.
- A failed deployment carries `failure`: `class` (`timeout`, `oom_killed`,
  `unhealthy`, `crashed`, `start_failed`, `smoke_failed`, `gate_failed`,
  `platform_error`), a `hint`, the failed candidate `container`, its `exit_code`,
  `oom_killed`, `health_log` and its last 50 log lines in `logs`. deployctl exits 10
  (start), 11 (smoke), 12 (traffic gate) or 13 (anything else), and the agent
  inspects the candidate it left stopped.
- Both reads are MCP tools too; `listLogs` shows only for tokens with `logs`.
- `POST /api/v1/metrics/query` (`queryMetrics`, body `query`, and `time` or
  `start`/`end`/`step`) runs PromQL over the series of the services the token's owner
  has a role on, span metrics included (`traces_span_metrics_*` by `service_name`,
  which is `<slug>-<env>`). Every selector gets a matcher for those services; a metric
  family Kalzone does not know reads nothing.
- `GET /api/v1/traces` (`searchTraces`: `service`, `env`, `since`, `min_duration_ms`,
  `errors_only`; at most 20) and `GET /api/v1/traces/:id` (`getTrace`) read Tempo,
  showing only spans of those services. All three need `read`.
- Grafana's datasource uids are `PLATFORM_GRAFANA_PROMETHEUS_UID` (`prometheus`) and
  `PLATFORM_GRAFANA_LOKI_UID` (`loki`).
- `/telemetry/all/loki/*` is the Loki datasource of Grafana's main org. It takes
  `Authorization: Bearer <PLATFORM_TELEMETRY_ALL_TOKEN>`, answers only reads, and sets
  `X-Scope-OrgID` to every tenant (`<service>-<env>`) plus `platform` and `fake`.
- Grafana is for platform admins: they are Admins of the main org, which holds every
  service, platform, database and queue dashboard, and everyone else gets `None`.
  The dashboards worker writes all of it at start, every 5 minutes, and on service,
  database, admin and removal changes, and it deletes any `team-*` org left from
  before roles moved to services. A proxied non-admin sends no role, so Grafana's
  `None` default keeps them out.
