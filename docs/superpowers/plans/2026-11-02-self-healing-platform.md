# Self-healing platform changes — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Give Kalzone what the remediation agent needs: enforced CPU limits, restart and live resize of a running container, narrow `remediate` scope, metrics/traces MCP tools, a CPU-throttling alert and an incident record.

**Architecture:** Two repos. kalzone-infra: deployctl and the app compose template apply a CPU limit; Grafana gains a throttling rule. kalzone: CPU default becomes "no limit"; a `remediate` scope gates rollback, queue pause/resume, restart and resize; restart/resize are runtime operations the controlplane queues and the host agent executes with `docker restart` / `docker update`; telemetry queries become API operations (and so MCP tools) scoped by team; incidents are a new small package.

**Tech Stack:** Go, gin, fx, MySQL migrations, swaggest operation metadata (auto-exposed as MCP tools), deployctl (Go), docker compose, Grafana provisioning YAML.

**Spec:** `docs/superpowers/specs/2026-11-02-self-healing-design.md` (sections 5 and 7 are this plan).

## Global Constraints

- Functions ≤ 20 lines (aim 5–15), ≤ 2 levels of nesting, **zero comments** in every file type.
- Branch `self-healing-platform` in both repos. Commit per task while working; before the PR rewrite history with the `layered-commits` skill (storage → rules → handlers+wiring+integration tests), no fix/wip commits, **no `Co-Authored-By` or attribution lines**.
- Merges are rebase-only. Ship kalzone-infra first (deployctl must understand `cpus` before the agent writes it), then kalzone.
- `cpu_millis: 0` means **no CPU limit**. Every existing service is migrated to `0` before enforcement reaches it; the default for new services is `0`.
- Resize ceiling: a new limit is at most **2×** the current one; total memory limits of Kalzone workloads ≤ `PLATFORM_WORKLOAD_MEMORY_BUDGET_MB`; one workload's CPU ≤ `PLATFORM_WORKLOAD_MAX_CPU_MILLIS` (prod: 3000 = 4 cores − 1).
- Resize never recreates the container.
- Remediation actions (rollback, pause/resume queue, restart, resize) are protectable: on a protected env they need bypass or a browser session, as other prod changes.
- The `remediate` scope must not allow createDeployment, reviseConfig, patchConfig, setSecret, createService, delete*, purgeDeadLetters.

## Review Focus

- Resize or restart of a service with **no live deployment** in that env → 409 with a hint, nothing queued, no revision written.
- Resize or restart while a **deployment is in progress** for the same service/env → 409 (colours are about to swap).
- **Agent down**: an operation not finished in 5 minutes becomes `failed` ("no agent picked it up"), so `wait` returns.
- `docker update` **fails** (e.g. memory below current usage) → operation `failed` with docker's stderr, and **no** config revision is written (the revision is written only after the agent reports success).
- A token with `remediate` but **without the service's team** → `team_not_granted` on every remediation operation and on incident writes.

---

## Part A — kalzone-infra

### Task 1: deployctl applies a CPU limit

**Files:**
- Modify: `deployctl/internal/service/service.go` (add field), `deployctl/internal/runtime/compose.go` (`Release.env`), `stack/compose.app.yml`
- Test: `deployctl/internal/service/service_test.go`, `deployctl/internal/runtime/compose_test.go`

**Interfaces:**
- Produces: service file key `cpus` (string, docker `--cpus` syntax, e.g. `"0.25"`; empty or `"0"` = no limit). Task 4 writes it.

- [ ] **Step 1: Failing tests**
  - `Test_Load_ReadsCPUs`: a service file with `cpus: "0.5"` loads with `CPUs == "0.5"`.
  - `Test_ReleaseEnv_PassesCPUs`: `Release{Service: Service{CPUs: "0.5"}}.env()` contains `CPUS=0.5`; with `CPUs: ""` it contains `CPUS=0`.
- [ ] **Step 2:** `go test ./deployctl/...` → both FAIL.
- [ ] **Step 3:** Add `CPUs string \`yaml:"cpus"\`` to `Service`; `env()` appends `"CPUS=" + cpusOrZero(r.Service.CPUs)`; `compose.app.yml` sets `cpus: ${CPUS:-0}` under `app`.
- [ ] **Step 4:** `go test ./deployctl/...` → PASS.
- [ ] **Step 5:** Verify compose semantics: `CPUS=0 docker compose -f stack/compose.app.yml config` renders without error, and on a scratch container `docker run --cpus 0 …` / compose with `cpus: 0` gives `HostConfig.NanoCpus == 0`. If compose rejects `0`, emit the `cpus` key only when set (use a compose override file chosen in `Release`), and record which in the commit message.
- [ ] **Step 6: Commit** `deployctl: apply a service's CPU limit`.

### Task 2: CPU throttling alert

**Files:**
- Modify: `stack/grafana/provisioning/alerting/rules.yml`
- Test: the existing provisioning check the repo runs in CI (`make test` / `test/`), or add `Test_Rules_HaveThrottlingRule` beside existing rule tests if there are any.

- [ ] **Step 1:** Add rule `Container CPU throttled` in group `kalzone`, same shape as `Container near memory limit`:
  expr `max by (name) (rate(container_cpu_cfs_throttled_periods_total{name!=""}[5m]) / rate(container_cpu_cfs_periods_total{name!=""}[5m]))`, threshold `> 0.5`, `for: 3m`, labels `severity: warning`, annotation summary `{{ $labels.name }} throttled {{ $value | humanizePercentage }} of CPU periods`.
- [ ] **Step 2:** Run the repo's config/provisioning tests → PASS. `docker run --rm -v $PWD/stack/grafana/provisioning:/p … ` is not needed if CI validates.
- [ ] **Step 3: Commit** `grafana: alert on CPU throttling`.

### Task 3 (infra release)

- [ ] Open the PR, merge (rebase), let the release install the new deployctl (`deployctl.sha` changes). Verify on the VPS: `docker inspect -f '{{.HostConfig.NanoCpus}}' api-prod-blue` still `0` after the next deploy of any service (old agent writes no `cpus`). Grafana shows the new rule.

---

## Part B — kalzone

### Task 4: CPU "0 = no limit" and the agent writes `cpus`

**Files:**
- Modify: `app/envconfig/entities/entities.go:18` (default `CPUMillis: 0`), envconfig spec validation (allow `0`), `internal/agent/deployctl/files.go` (`serviceFile.CPUs`)
- Create: `migrations/000017_cpu_unlimited.up.sql` / `.down.sql`
- Test: `app/envconfig/entities/*_test.go`, `internal/agent/deployctl/deployctl_test.go`, `internal/integration/tests/config_patch_test.go`

**Interfaces:**
- Produces: `func cpusOf(millis int) string` in `files.go` — `0 → ""`, `250 → "0.25"`, `1500 → "1.5"`.

- [ ] **Step 1: Failing tests**
  - `Test_DefaultSpec_HasNoCPULimit`: default spec `CPUMillis == 0`.
  - `Test_ServiceDefinition_WritesCPUs`: workload with `CPUMillis: 250` → `serviceFile.CPUs == "0.25"`; with `0` → `""` and key omitted (`omitempty`).
  - Integration `Test_PatchConfig_AcceptsZeroCPU`: patch `{"spec":{"cpu_millis":0}}` → 200, revision shows `cpu_millis: 0`.
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** Implement. Migration up: `UPDATE config_revisions SET spec = JSON_SET(spec, '$.cpu_millis', 0) WHERE JSON_EXTRACT(spec, '$.cpu_millis') = 250;` down: no-op (`SELECT 1;`) — the 250 was never applied.
- [ ] **Step 4:** `make test` and the integration suite → PASS.
- [ ] **Step 5: Commit** `envconfig: no CPU limit unless a service sets one`.

### Task 5: `remediate` scope and narrow actions

**Files:**
- Modify: `pkg/scope/scope.go`, `app/authz/authz.go`, `app/authz/token.go`, `app/deploy/usecases/deployments/schedule.go` (rollback path), `app/queue/usecases/queues/queues.go` (pause/resume path), token pages/forms that list scopes
- Test: `pkg/scope/scope_test.go`, `app/authz/token_test.go`, `internal/integration/tests/token_access_test.go`

**Interfaces:**
- Produces: `scope.Remediate = "remediate"`; actions `authz.Rollback = "deploy.rollback"`, `authz.PauseQueue = "queue.pause"`, `authz.RestartWorkload = "runtime.restart"`, `authz.ResizeWorkload = "runtime.resize"`. `scopeOf` becomes `map[Action][]scope.Scope`: Rollback `{Deploy, Remediate}`, PauseQueue `{Services, Remediate}`, Restart/Resize `{Deploy, Remediate}`; all four protectable. Human role rule for the four = the rule for `Deploy`.

- [ ] **Step 1: Failing tests**
  - `Test_Parse_KnowsTheRemediateScope`.
  - `Test_TokenGate_RemediateAllowsRollbackPauseRestartResize` and `Test_TokenGate_RemediateRefusesDeployConfigSecretsServices` (Deploy, EditConfig, EditSecrets, CreateService, EditQueue → `MissingScope`).
  - `Test_TokenGate_DeployScopeStillRollsBack`.
  - Integration `Test_RemediateToken_RollsBackButCannotDeploy`: token `[read, remediate, protected]` + bypass on team T: `rollbackDeployment` on prod → 202; `createDeployment` → 403 missing scope `deploy`; `pauseQueue` → 200; `purgeDeadLetters` → 403; `reviseConfig` → 403.
  - Integration `Test_RemediateToken_OtherTeam_NotGranted` (Review Focus 5) for rollback and pause.
- [ ] **Step 2:** run → FAIL.
- [ ] **Step 3:** Implement; `tokenGate` passes when the token has any of the action's scopes; `MissingScope` names the first. Rollback schedules with `authz.Rollback`; pause/resume gate with `authz.PauseQueue` (updateQueue keeps `EditQueue`).
- [ ] **Step 4:** → PASS (unit + integration).
- [ ] **Step 5: Commit** `authz: remediate scope for reversible fixes`.

### Task 6: runtime operations storage

**Files:**
- Create: `migrations/000018_runtime_operations.up.sql` / `.down.sql`, `app/deploy/entities/operation.go`, `app/deploy/repositories/mysql/operations.go`
- Test: `app/deploy/repositories/mysql/operations_test.go` (testdb)

**Interfaces:**
- Produces:
  ```go
  type OperationKind string // "restart" | "resize"
  type OperationStatus string // "pending" | "in_progress" | "succeeded" | "failed"
  type Operation struct {
      ID, ServiceID, Environment, Workload string
      Kind OperationKind
      CPUMillis, MemoryMB *int
      Status OperationStatus
      Agent, Error, ActorID, TokenID string
      CreatedAt time.Time
      FinishedAt *time.Time
  }
  ```
  Store methods: `CreateOperation(ctx, Operation) error`, `OldestPendingOperation(ctx) (Operation, bool, error)`, `TransitionOperation(ctx, Operation, from OperationStatus) error` (Conflict when status moved), `GetOperation(ctx, id) (Operation, error)`, `ExpirePendingOperations(ctx, before time.Time) (int, error)`.
- Table `runtime_operations`: columns above, `KEY (status, created_at)`, `KEY (service_id, environment, created_at)`.

- [ ] **Step 1:** Failing repo tests: create→get round trip; oldest pending order; transition conflict on stale status; expire marks only pending older than `before` as failed with error `no agent picked it up`.
- [ ] **Step 2:** FAIL → **Step 3:** implement → **Step 4:** PASS.
- [ ] **Step 5: Commit** `deploy: store runtime operations`.

### Task 7: restart and resize usecase

**Files:**
- Create: `app/deploy/usecases/runtime/operations.go`, `app/deploy/usecases/runtime/ceiling.go`
- Modify: `pkg/config` (two new env vars), `cmd/controlplane/modules/deploy.go` (wiring), sweeper registration for expiry
- Test: `app/deploy/usecases/runtime/operations_test.go`, `ceiling_test.go`

**Interfaces:**
- Consumes: Task 5 actions, Task 6 store, the envconfig usecase to read the current spec and write a revision.
- Produces:
  ```go
  type ResizeRequest struct{ CPUMillis, MemoryMB *int }
  func (u RuntimeUsecase) Restart(ctx context.Context, a actor.Actor, service, env string) (entities.Operation, error)
  func (u RuntimeUsecase) Resize(ctx context.Context, a actor.Actor, service, env string, r ResizeRequest) (entities.Operation, error)
  func (u RuntimeUsecase) Operation(ctx context.Context, a actor.Actor, id string) (entities.Operation, error)
  func (u RuntimeUsecase) FinishOperation(ctx context.Context, agent, id string, failure string) error
  func checkCeiling(current, requested entities.RuntimeSpec, used Budget, limits Ceiling) error
  ```
  Config: `PLATFORM_WORKLOAD_MEMORY_BUDGET_MB` (prod: live sum + 1024, see Task 12), `PLATFORM_WORKLOAD_MAX_CPU_MILLIS` (prod 3000).

- [ ] **Step 1: Failing tests** (fakestore):
  - `Test_Resize_RefusesMoreThanDouble` (500 → 1001 refused, 500 → 1000 ok; memory same).
  - `Test_Resize_RefusesCPUWhenUnlimited` (current 0 → invalid, hint "set cpu_millis with patchConfig first").
  - `Test_Resize_RefusesOverMemoryBudget` (sum of current memory of deployed workloads − old + new > budget).
  - `Test_Resize_RefusesOverMaxCPU`.
  - `Test_Restart_NoLiveDeployment_Conflict` and `Test_Resize_DeployInProgress_Conflict` (Review Focus 1, 2).
  - `Test_FinishOperation_ResizeSuccess_WritesRevision` (new revision with new spec, message `resize by <actor name>`, no deployment created) and `Test_FinishOperation_ResizeFailure_WritesNoRevision` (Review Focus 4).
  - `Test_ExpireOperations_FailsAfter5Minutes` (Review Focus 3).
  - `Test_Resize_NeedsApproval_WithoutBypass` → `CodeApprovalRequired` (no change request support for operations this round).
- [ ] **Step 2:** FAIL → **Step 3:** implement; audit events `runtime.restart` / `runtime.resize` with token id; bypass published via `authz.PublishBypass` → **Step 4:** PASS.
- [ ] **Step 5: Commit** `deploy: restart and resize running workloads`.

### Task 8: the agent runs operations

**Files:**
- Modify: `pkg/agentapi/agentapi.go`, `app/deploy/handlers/agentapi/agentapi.go`, `app/deploy/usecases/agents/*.go`, `internal/agent/agent.go`, `internal/agent/deployctl/` (new `operations.go`)
- Test: `internal/agent/deployctl/operations_test.go`, `internal/agent/agent_test.go`, `internal/integration/tests/agent_test.go`

**Interfaces:**
- Produces: `agentapi.Operation{ID, Workload, Kind string; CPUMillis, MemoryMB *int}`, routes `POST /agent/v1/operations/claim` (204 when none) and `POST /agent/v1/operations/:id/finish` body `{error string}`. Agent: `func (r Runtime) Run(ctx, op agentapi.Operation) error` resolves the live container from `state/<workload>.json` colour, then
  - restart: `docker restart <container>`;
  - resize: `docker update [--cpus <cpusOf(cpu)>] [--memory <m>m --memory-swap <m>m] <container>`.
- [ ] **Step 1:** Failing tests with a fake docker binary (as existing deployctl tests do): exact argv for restart, cpu-only resize, memory-only resize, both; missing state file → error `no live container for <workload>`. Agent loop test: claims an operation between deployment polls and finishes it with docker's stderr on failure. Integration: restart via API → agent claims → finish → `getOperation` succeeded.
- [ ] **Step 2:** FAIL → **Step 3:** implement (the agent polls operations in the same loop as deployments; an operation never runs concurrently with a deployment of the same workload) → **Step 4:** PASS.
- [ ] **Step 5: Commit** `agent: run restart and resize operations`.

### Task 9: restart/resize API and MCP tools

**Files:**
- Modify: `app/deploy/handlers/runtime/runtime.go` (operations), `internal/mcpserver` wait support
- Test: `internal/integration/tests/runtime_operations_test.go`, `internal/integration/tests/mcp_test.go`, contract/route parity tests

**Interfaces:**
- Produces operations (become MCP tools automatically):
  - `restartService` `POST /runtime/:service/:env/restart` → 202 `{id, kind, status, …}`
  - `resizeService` `POST /runtime/:service/:env/resize` body `{cpu_millis?, memory_mb?}` (at least one) → 202
  - `getOperation` `GET /operations/:id`
  - `?wait=true` on the two writes and `wait` tool kind `operation`, like deployments.
- [ ] **Step 1:** Failing integration tests: happy path for both with `wait=true` → `succeeded`; resize body empty → 400 field hint; Review Focus 1, 2 and 5 over HTTP; MCP lists `restartService`, `resizeService`, `getOperation` for a `remediate` token and not for a `read`-only one.
- [ ] **Step 2:** FAIL → **Step 3:** implement → **Step 4:** PASS (`make test`, integration, contract).
- [ ] **Step 5: Commit** `runtime: restart and resize operations in the API`.

### Task 10: metrics and traces queries

**Files:**
- Modify: `app/observe/usecases/telemetry/` (new `query.go`, `traces.go`), `app/observe/repositories/upstream/upstream.go` (Tempo), `app/observe/entities/scope.go` (span metrics rule), `pkg/config` (`PLATFORM_TELEMETRY_TEMPO_URL`, prod `http://tempo:3200`), `app/observe/handlers/telemetry/` (new operations), `internal/faketelemetry` (Tempo fake)
- Test: `app/observe/usecases/telemetry/query_test.go`, `traces_test.go`, `app/observe/entities/scope_test.go`, `internal/integration/tests/telemetry_test.go`

**Interfaces:**
- Produces operations:
  - `queryMetrics` `POST /metrics/query` body `{team, query, time?}` or `{team, query, start, end, step}` → Prometheus result as returned. Authz: action `ReadTelemetry` (scope `read`) + team grant; the query is scoped with the existing `scopedForm`.
  - `searchTraces` `GET /traces?team=&service=&env=&since=15m&min_duration_ms=&errors_only=` → `{items:[{trace_id, root_service, root_name, start, duration_ms, error}]}`, max 20. The controlplane builds the TraceQL (`{ resource.service.name = "<slug>-<env>" && duration > Xms && status = error }`); `service` must be in the team's scope; without `service`, all the team's services (`=~`).
  - `getTrace` `GET /traces/:id?team=` → spans `{service, name, start, duration_ms, status, attributes}`; spans of services outside the team's scope are dropped; 404 if none remain.
  - `scopeRules` gains `{prefix: "traces_span_metrics_", limit: s.deployed("service_name")-style matcher}` limited on `service_name` to the team's workloads (`<slug>-<env>`, verified live 2026-11-02: `traces_span_metrics_calls_total{service_name="api-prod"}`). The collector also emits `service_name="traefik"`, which belongs to no team and stays out of team scope.
- [ ] **Step 1:** Failing tests: query scoped (a selector for another team's container gets the team matcher injected — reuse the scope test pattern); token on another team → `team_not_granted`; TraceQL built exactly for each filter combination; foreign spans dropped; service outside scope → 403.
- [ ] **Step 2:** FAIL → **Step 3:** implement → **Step 4:** PASS.
- [ ] **Step 5: Commit** `observe: metrics and traces queries for agents`.

### Task 11: incidents

**Files:**
- Create: `migrations/000019_incidents.up.sql` / `.down.sql`, `app/incident/{entities,repositories/mysql,usecases/incidents,handlers/incidents}/…`, `cmd/controlplane/modules/incident.go`
- Test: repo test, usecase test, `internal/integration/tests/incidents_test.go`

**Interfaces:**
- Produces:
  ```go
  type Status string // "investigating" | "fixed" | "escalated" | "failed"
  type Incident struct {
      ID, TeamID, Environment, Alert string
      Services []string
      Status Status
      Report string
      Actions []string
      TokenID string
      StartedAt time.Time
      EndedAt *time.Time
  }
  ```
  Operations: `createIncident` `POST /incidents` `{team, environment, alert, services}` → 201 `investigating`; `finishIncident` `PATCH /incidents/:id` `{status, report, actions}` (status ≠ investigating; once finished, 409); `listIncidents` `GET /incidents?team=&status=` (newest first, `{items,next_cursor}`); `getIncident` `GET /incidents/:id`. Writes: action `RecordIncident` scope `remediate`, team grant, not protectable. Reads: `read`. Report ≤ 16 KiB.
- [ ] **Step 1:** Failing tests: create→finish→get; finish twice → 409; other team → `team_not_granted`; `read` token cannot write; list filters by status.
- [ ] **Step 2:** FAIL → **Step 3:** implement → **Step 4:** PASS.
- [ ] **Step 5: Commit** `incident: record what the remediation agent did`.

### Task 12: ship and verify

- [ ] Rewrite history with `layered-commits`; PR; CI green; merge (rebase); wait for CI on the merged SHA, then dispatch Release.
- [ ] Add `PLATFORM_WORKLOAD_MEMORY_BUDGET_MB` = sum of live workload `memory_mb` + 1024 (limits overcommit: today ≈ 3.2 GB of limits; 3500 would block every resize), `PLATFORM_WORKLOAD_MAX_CPU_MILLIS=3000`, `PLATFORM_TELEMETRY_TEMPO_URL=http://tempo:3200` to the controlplane env through kalzone-infra Terraform (tfvars backup first in `~/workspace/kalzone/backups`), apply; agent image bumped to the release.
- [ ] Verify on prod:
  - every `config_revisions` current spec has `cpu_millis` 0; `docker inspect` NanoCpus 0 on Plateful/lolgrid/site containers after their next deploy.
  - On `kalzone-site` **dev**: `patchConfig cpu_millis=250` + `applyConfig` → NanoCpus 250000000; `resizeService cpu_millis=500 wait=true` → succeeded, NanoCpus 500000000, container StartedAt unchanged, new revision present; `resizeService cpu_millis=1500` → refused (more than double); `restartService` → StartedAt changes; restore `cpu_millis=0` + `applyConfig`.
  - `queryMetrics` and `searchTraces` answer through the `kalzone` MCP for team plateful.
  - `createIncident`/`finishIncident` round trip on team plateful, then leave it (it documents the test).
- [ ] Update memory with what went live.
