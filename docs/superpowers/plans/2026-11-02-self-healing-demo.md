# OpenTelemetry demo on Kalzone — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Run a trimmed OpenTelemetry demo 3.1.0 as Kalzone prod services, sending telemetry to the platform, with the fault lever (flagd) and the load generator in a team the remediation agent cannot see.

**Architecture:** Two Kalzone teams: `otel-demo` (the shop) and `otel-chaos` (flagd + load generator). Every service runs the pinned upstream image mirrored to Docker Hub, except three thin wrappers (flagd reading its flags from config, postgres with the demo's init SQL baked in, and nothing else unless verification proves it needed). Only `otel-frontend-proxy` has a public host; everything else is a Kalzone worker reached by its network alias `<slug>-prod`. Kalzone gains "a worker may run its image's own command".

**Tech Stack:** Kalzone MCP/API, deployctl (Go), Docker, OpenTelemetry demo 3.1.0 (`ghcr.io/open-telemetry/demo:3.1.0-<service>`, `ghcr.io/open-feature/flagd:v0.16.0`, `postgres:18.4`, `ghcr.io/valkey-io/valkey:9.0.4-alpine3.23`).

**Spec:** `docs/superpowers/specs/2026-11-02-self-healing-design.md` (section 6). Depends on Plan 1 (`2026-11-02-self-healing-platform.md`) being live: CPU limits enforced, `cpu_millis 0` = no limit.

## Global Constraints

- Functions ≤ 20 lines, ≤ 2 nesting levels, **zero comments** in every file type (Dockerfiles, scripts, YAML included). No `Co-Authored-By`. One commit per layer, rewritten with `layered-commits` before the PR.
- Demo version pinned to **3.1.0**. Upstream source of truth: `https://raw.githubusercontent.com/open-telemetry/opentelemetry-demo/3.1.0/compose.yaml` and `.env`.
- Teams: `otel-demo`, `otel-chaos`. Slugs prefixed `otel-` (demo) and `chaos-` (chaos), so alert routing can match on the prefix. All services in **prod**.
- Every container has a `memory_mb`. The demo's sum of limits stays ≤ 1600 MB.
- The remediation agent must never be able to see or change `otel-chaos`.
- Never touch Plateful, lolgrid or kalzone-site services.

## Review Focus

- A demo service whose SDK only exports OTLP over HTTP: Kalzone's compose forces `OTEL_EXPORTER_OTLP_PROTOCOL=grpc` to `otel-collector:4317` and env_file cannot override it → its traces silently vanish. Task 4 verifies traces per service and lists any that don't arrive.
- VPS memory: ~3.3 GB free and no swap. Rollout in Task 4 is incremental with a free-memory check between batches; stop if `MemAvailable` < 1200 MB.
- A worker with no command must still refuse to start a service that has neither host nor command **unless** it is explicitly marked `image_command: true` — so an existing web service never silently becomes a worker.
- Turning a flag on must be a config revision of `chaos-flagd` plus `applyConfig`, nothing else.
- `PLATFORM_WORKLOAD_MEMORY_BUDGET_MB` (Plan 1, Task 12) counts limits, which already overcommit (today's Kalzone workloads sum ≈ 3.2 GB of limits). Set it to current sum + demo sum + 1024, not 3500, or every demo resize is refused.

---

### Task 1: workers may run their image's own command

**Files:**
- kalzone: `app/envconfig/entities/entities.go` (Spec gains `ImageCommand bool \`json:"image_command"\``), its validation, `internal/agent/deployctl/files.go` (`asWorker`), `pkg/agentapi` Spec, envconfig DTOs/OpenAPI
- kalzone-infra: `deployctl/internal/service/service.go` (`validateWorker`), `deployctl/internal/runtime/compose.go` (choose `compose.app.yml` alone, without `compose.worker.yml`, when a worker has no command), `stack/compose.worker.yml` unchanged
- Tests: kalzone `internal/agent/deployctl/deployctl_test.go`, envconfig tests, integration `config_patch_test.go`; infra `service_test.go`, `compose_test.go`

**Interfaces:**
- Produces: service yml `kind: worker` with no `command` is valid; deployctl then runs the image's default entrypoint/cmd.

- [ ] **Step 1: Failing tests**
  - `Test_ServiceDefinition_WorkerWithImageCommand`: spec `{Host:"", ImageCommand:true, Command:""}` → yml `kind: worker`, no `command`.
  - `Test_ServiceDefinition_WorkerWithoutCommandRefused`: `{Host:"", ImageCommand:false, Command:""}` → error unchanged.
  - `Test_Spec_ImageCommandAndCommandExclusive`: both set → `Invalid` field `spec.image_command`.
  - infra `Test_Load_WorkerWithoutCommand` valid; `Test_Compose_WorkerWithoutCommandUsesAppFile` → compose files `[compose.app.yml]`.
- [ ] **Step 2:** FAIL → **Step 3:** implement → **Step 4:** PASS (`make test` both repos, integration).
- [ ] **Step 5:** commit per repo `deployctl: workers can run the image's command` / `envconfig: image_command for workers`.

### Task 2: images and wrappers

**Files:**
- Create repo `adrianozp/otel-demo-kalzone` (public): `flagd/Dockerfile`, `flagd/entrypoint.sh`, `postgres/Dockerfile`, `postgres/init.sql` (copied verbatim from upstream `src/postgresql/init.sql` at 3.1.0), `flagd/demo.flagd.json` (upstream `src/flagd/demo.flagd.json` at 3.1.0, as the default), `scripts/mirror.sh`, `README.md`

**Interfaces:**
- Produces Docker Hub tags `adrianozdp/otel-<service>:3.1.0` for: `ad cart checkout currency email frontend frontend-proxy image-provider payment product-catalog quote recommendation shipping load-generator`, plus `adrianozdp/otel-flagd:3.1.0-k1`, `adrianozdp/otel-astronomy-db:3.1.0-k1`, `adrianozdp/otel-valkey-cart:3.1.0`.
- flagd wrapper: base `ghcr.io/open-feature/flagd:v0.16.0` plus a static busybox; entrypoint writes `$FLAGD_FLAGS_JSON` (fallback: the baked default file) to `/etc/flagd/demo.flagd.json`, then `exec /flagd-build start --uri file:/etc/flagd/demo.flagd.json` (check the real binary path in the base image).
- postgres wrapper: `FROM postgres:18.4`, `COPY init.sql /docker-entrypoint-initdb.d/`.

- [ ] **Step 1:** Write the files; `mirror.sh` pulls each upstream tag, retags, pushes, and builds/pushes the two wrappers. Docker Hub login with `~/.config/platform/dockerhub-token` (user `adrianozdp`).
- [ ] **Step 2:** Run it; verify each tag with `docker manifest inspect`.
- [ ] **Step 3:** Smoke-test the wrappers locally: `docker run -e FLAGD_FLAGS_JSON="$(cat flagd/demo.flagd.json)" adrianozdp/otel-flagd:3.1.0-k1` serves on 8013; `docker run -e POSTGRES_PASSWORD=x adrianozdp/otel-astronomy-db:3.1.0-k1` creates `astronomy_db` with the products table.
- [ ] **Step 4:** Commit and push the repo (main, it is new and only holds packaging).

### Task 3: teams, services and config

Done through the `kalzone` MCP (token `claude-teams`, bypass), recorded as a script `scripts/kalzone-setup.md` in the otel-demo-kalzone repo listing every call, so it can be replayed.

- [ ] **Step 1:** Create teams `otel-demo` and `otel-chaos` (browser if the MCP has no team creation — ask the user; teams tools are out of MCP v1). Add the user as maintainer.
- [ ] **Step 2:** `createService` for each, `image_repository` = the Docker Hub repo from Task 2, then `registerRelease` with the tag. Services and their prod config (`spec` + `env`):

| Slug | Team | Image | Spec | Key env |
|---|---|---|---|---|
| `otel-frontend-proxy` | otel-demo | otel-frontend-proxy | host `otel.kalz.one`, port 8080, health `/`, mem 90 | `ENVOY_PORT=8080`, `FRONTEND_HOST=otel-frontend-prod`, `FRONTEND_PORT=8080`, `IMAGE_PROVIDER_HOST=otel-image-provider-prod`, `IMAGE_PROVIDER_PORT=8081`, `FLAGD_HOST=chaos-flagd-prod`, `FLAGD_PORT=8013`, the other upstream hosts (`FLAGD_UI_HOST`, `GRAFANA_HOST`, `JAEGER_HOST`, `LOCUST_WEB_HOST`, `OTEL_COLLECTOR_HOST`) set to `otel-frontend-prod` so envoy resolves them |
| `otel-frontend` | otel-demo | otel-frontend | worker, image_command, port 8080, mem 250 | `FRONTEND_ADDR=:8080`, every `*_ADDR` → `<slug>-prod:<port>` |
| `otel-product-catalog` | otel-demo | otel-product-catalog | worker, image_command, mem 32 | `PRODUCT_CATALOG_PORT=3550`, `DB_CONNECTION_STRING=postgres://astronomy_user:astronomy_password@otel-astronomy-db-prod/astronomy_db?sslmode=disable`, `FLAGD_HOST/PORT`, `OTEL_SEMCONV_STABILITY_OPT_IN=database` (no `OTEL_CONFIG_FILE`) |
| `otel-astronomy-db` | otel-demo | otel-astronomy-db | worker, image_command, mem 128, **cpu_millis 250** | `POSTGRES_PASSWORD` as a secret |
| `otel-cart` + `otel-valkey-cart` | otel-demo | … | workers, mem 160 / 32 | `VALKEY_ADDR=otel-valkey-cart-prod:6379` |
| `otel-checkout`, `otel-currency`, `otel-email`, `otel-payment`, `otel-shipping`, `otel-quote`, `otel-recommendation`, `otel-ad`, `otel-image-provider` | otel-demo | … | workers, image_command, mem from upstream compose (recommendation 256, ad 300) | ports and `*_ADDR` from upstream `.env`, hosts rewritten to `<slug>-prod` |
| `chaos-flagd` | otel-chaos | otel-flagd | worker, image_command, mem 75 | `FLAGD_FLAGS_JSON` = upstream default file (all flags off) |
| `chaos-load-generator` | otel-chaos | otel-load-generator | worker, image_command, mem 300 | `LOCUST_HOST=http://otel-frontend-proxy-prod:8080`, `LOCUST_USERS=5`, `LOCUST_AUTOSTART=true`, `LOCUST_HEADLESS=true`, `LOCUST_BROWSER_USER_WEIGHT=0`, `FLAGD_HOST=chaos-flagd-prod` |

  Upstream env names come from `compose.yaml` per service; copy each service's environment list and rewrite only hosts. Every other upstream `*_HOST` value becomes the right `<slug>-prod`.
- [ ] **Step 3:** For each service, `getConfig` shows the expected spec; `searchConfig` finds no stale upstream hostname (`cart:`, `flagd:` etc. without the `-prod` suffix).

### Task 4: incremental rollout and verification

- [ ] **Step 1:** Before: record `free -m` on the VPS. Deploy in batches, checking `MemAvailable` ≥ 1200 MB after each: (a) `otel-astronomy-db`, `otel-valkey-cart`, `chaos-flagd`; (b) `otel-product-catalog`, `otel-currency`, `otel-cart`, `otel-ad`, `otel-recommendation`, `otel-quote`, `otel-shipping`, `otel-email`, `otel-payment`, `otel-image-provider`; (c) `otel-checkout`, `otel-frontend`, `otel-frontend-proxy`; (d) `chaos-load-generator`. Stop and report if a batch breaks the threshold.
- [ ] **Step 2:** `https://otel.kalz.one/` renders the shop; `/api/products` returns products (proves catalog → postgres).
- [ ] **Step 3:** Telemetry: `searchTraces` for team otel-demo returns traces with spans from `otel-frontend-prod`, `otel-product-catalog-prod` (with DB spans), `otel-checkout-prod`; `queryMetrics` `sum by (service_name) (rate(traces_span_metrics_calls_total{service_name=~"otel-.*"}[5m]))` is non-zero for most services. List the services with no telemetry and why (gRPC vs HTTP exporter); fix only if the scene depends on it (frontend-proxy, frontend, product-catalog).
- [ ] **Step 4:** `docker inspect otel-astronomy-db-prod-<colour>` NanoCpus 250000000; `container_cpu_cfs_periods_total{name=~"otel-astronomy-db-prod.*"}` exists in Prometheus.
- [ ] **Step 5:** Isolation: a token on team `otel-demo` only gets 403/404 for `chaos-flagd` config and `chaos-*` logs; `searchTraces` for otel-demo never returns `chaos-*` spans.
- [ ] **Step 6:** Flag flip works: `patchConfig chaos-flagd` setting `productCatalogFailure` on + `applyConfig` → `/api/products/OLJCESPC7Z` returns 5xx within a minute; revert both. Memory/CPU of the whole demo after 30 min recorded in the ledger.
- [ ] **Step 7:** Set `PLATFORM_WORKLOAD_MEMORY_BUDGET_MB` = sum of all current Kalzone workload `memory_mb` (live) + 1024 through Terraform (tfvars backup first); apply.
- [ ] **Step 8:** Update memory with what is live (hosts, teams, slugs, budget).
