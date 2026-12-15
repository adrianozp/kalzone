# Runtime Workloads Split Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Move the running-workload half of `app/services/deploy` into a new context, `app/runtime/workloads`. Behavior, URLs and schema stay the same.

**Architecture:** The split goes bottom-up in three layers:
1. Entities and MySQL repositories move first. `deploy` code that still needs them points at the new package for the time being.
2. The usecases move next, and `deploy`'s `agents` usecase becomes `execution`.
3. The handlers come last. The `/agent/v1` routes split between the two contexts behind a shared `internal/agentauth` guard, and `modules/workloads.go` wires the new context.

After the last layer, `deploy` imports nothing from `app/runtime`.

**Tech Stack:** Go, gin, gorm/MySQL, Uber fx, testify.

**Spec:** `docs/superpowers/specs/2026-12-15-runtime-workloads-design.md`

## Global Constraints

- Every commit builds with `go build ./...` and `go vet ./...`, and passes `go test -p 1 -count=1 ./...` against MySQL on 127.0.0.1:3306.
- Nothing changes in the URLs, the `pkg/agentapi` contract, `internal/agent`, the migrations or the table names.
- At the end, `git grep -n 'app/runtime' -- app/services/deploy` is empty, and `app/runtime/workloads` imports `app/services/deploy` only under `repositories/deploy`.
- No comments in any file. Function bodies are at most 20 lines, with at most 2 levels of nesting.
- Use `git mv` for whole files, so history follows them.

## Review Focus

1. **An agent with a wrong or missing token** must get 401 on the routes that moved to runtime (`/status`, `/platform/:name`, `/operations/*`), the same as on deploy's routes. The test goes in Task 3, `agentauth`.
2. **Every authenticated agent call refreshes `agents.last_seen_at`,** including the runtime-only `POST /status`. The test goes in Task 3, in the integration test `agent_test.go`.
3. **Deleting a service still forgets its runtime statuses.** The test goes in Task 2 (`Forget`), and the existing `decommission_test.go` covers it end to end.
4. **The resize ceiling still counts every live, non-removed deployment and skips removals.** The test goes in Task 2: the moved `ceiling_test.go`, now on `LiveDeployment.Removal`.
5. **The route table is identical before and after.** The test goes in Task 3: `routes_test.go` and `contract_test.go` pass unchanged.

---

### Task 1: Storage. Workload entities and repositories

**Files:**
- Create `app/runtime/workloads/entities/`. With `git mv` from `app/services/deploy/entities/`, move `operation.go`, plus `platform.go` and its test. Then add:
  - `agent.go` holds `Agent`, cut from deploy `entities.go`.
  - `status.go` holds `RuntimeStatus`, `Snapshot`, `RuntimeView`, `Usage` and `StaleAfter`, cut from deploy `diagnostics.go`. It also gets `ClipHealthLog`.
  - `refs.go` holds `ServiceRef`, `Spec` and `LiveDeployment`.
  - Move the tests that cover these types too.
- Create `app/runtime/workloads/repositories/mysql/`:
  - `git mv` `operations.go`, `platform.go` and `runtime.go`, each with its test. `runtime.go` and its test become `statuses.go` and `statuses_test.go`.
  - Add `agents.go`, holding the `agent` model plus `TouchAgent` and `Agents`, cut from deploy `model.go` and `events.go`.
  - Add `workloads.go`, holding `WorkloadRepository`.
- Create `app/runtime/workloads/repositories/{catalog,envconfig}/`. Each gets one file and a test.
- `git mv` `app/services/deploy/repositories/{metrics,author}` → `app/runtime/workloads/repositories/{metrics,author}`.
- Create `app/runtime/workloads/repositories/deploy/deploy.go` and `deploy_test.go`.
- Modify:
  - `app/services/deploy/entities/diagnostics.go`: keep `Failure` and the hints.
  - `app/services/deploy/repositories/mysql/{model,events}.go`.
  - Every importer that `go build ./...` names. They import the new package for now.
- Modify `internal/integration/tests/agent_test.go`, imports only.

**Interfaces:**
- Produces, in package `app/runtime/workloads/entities`:
  - `type ServiceRef struct{ ID, Slug string; Decommissioning bool }`
  - `type Spec struct{ MemoryMB, CPUMillis int }`
  - `type LiveDeployment struct{ ServiceID, Environment string; Removal bool }`
  - `func ClipHealthLog(lines []string) []string`. It keeps the last 3 lines, each at most 500 bytes, with the same values deploy's `Failure.Clipped` uses for `HealthLog`.
  - `Agent`, `RuntimeStatus`, `Snapshot`, `RuntimeView`, `Usage`, `StaleAfter`, `Operation*` and `Platform*`, with the same fields and methods as today.
- Produces, in package `app/runtime/workloads/repositories/mysql`:
  - `type WorkloadRepository struct` and `func NewWorkloadRepository(db *gorm.DB) WorkloadRepository`.
  - Its methods are `TouchAgent`, `Agents`, `SaveRuntime`, `Runtime`, `SavePlatform` and `Platform`, with today's signatures on the new entities.
  - It also has `DeleteStatuses(ctx context.Context, serviceID string) error`, which is today's `DeleteRuntime`.
  - `OperationRepository` and `NewOperationRepository`, unchanged.
- Produces, in package `repositories/catalog`:
  - `type ServiceFinder interface{ Get(ctx, slug) (catalog.Service, error); GetByID(ctx, id) (catalog.Service, error) }`
  - `func NewLookup(services ServiceFinder) Lookup`
  - `Lookup.FindService(ctx, slug) (entities.ServiceRef, error)` and `Lookup.FindServiceByID(ctx, id) (entities.ServiceRef, error)`.
- Produces, in package `repositories/envconfig`:
  - `type Configs interface{ Current(...); ReviseResources(...) }`, with the same two signatures deploy's `envconfig.Configs` declares.
  - `func NewSource(configs Configs) Source`
  - `Source.CurrentSpec(ctx, serviceSlug, environment string) (entities.Spec, error)`
  - `Source.ReviseResources(ctx, a actor.Actor, serviceSlug, environment string, cpuMillis, memoryMB *int) error`
- Produces, in package `repositories/deploy`:
  - `type Store interface{ LatestSucceeded(...); Active(...); AllLive(...) }` on deploy entities, satisfied by deploy's `mysql.DeploymentRepository`.
  - `func NewRunning(store Store) Running`
  - `Running.Live(ctx, serviceID, environment string) (entities.LiveDeployment, bool, error)`
  - `Running.Deploying(ctx, serviceID, environment string) (bool, error)`
  - `Running.AllLive(ctx) ([]entities.LiveDeployment, error)`

- [ ] **Step 1: Write the failing adapter tests.**
  - In `repositories/deploy/deploy_test.go`:
    - `Test_Live_MapsRemovalStrategy`: `LatestSucceeded` returns a deployment with `StrategyRemove`, so `Live` returns `Removal: true, found: true`.
    - `Test_Deploying_TrueWhenAnyActive`: `Active` returns one, so `true`.
    - `Test_AllLive_KeepsServiceAndEnvironment`.
  - In `repositories/envconfig/envconfig_test.go`, `Test_CurrentSpec_TakesLimits`: a revision with memory 256 and CPU 500 gives `entities.Spec{MemoryMB: 256, CPUMillis: 500}`.
  - In `entities/status_test.go`, `Test_ClipHealthLog_KeepsLastThreeClipped`: 5 lines of 600 bytes become the last 3, each 500 bytes long.
- [ ] **Step 2: Run** `go test ./app/runtime/workloads/...`. Expected: FAIL, packages missing.
- [ ] **Step 3: Move the files, add the new ones and repoint the importers.** Deploy's `agents.ReportStatus` calls `entities.ClipHealthLog` in place of `Failure{HealthLog: …}.Clipped()`. `deployments.ForgetRuntime` stays for now and calls `DeleteStatuses` on the workload repository; Task 2 removes it.
- [ ] **Step 4: Run** `go build ./... && go vet ./... && go test -p 1 -count=1 ./...`. Expected: everything passes.
- [ ] **Step 5: Commit** "Move workload entities and storage to app/runtime/workloads".

### Task 2: Rules. Workload usecases, deploy execution

**Files:**
- `git mv` `app/services/deploy/usecases/runtime` → `app/runtime/workloads/usecases/workloads`. That is the package `workloads`, and `RuntimeUsecase` becomes `WorkloadsUsecase`.
- `git mv` `app/services/deploy/usecases/platform` → `app/runtime/workloads/usecases/platform`. Add `ReportPlatform` with `clippedHistory`, moved from deploy `agents/platform.go`, and move `agents/platform_test.go` alongside.
- Create `app/runtime/workloads/usecases/agents/agents.go` with `Heartbeat`, `Agents`, `ReportStatus` and `Forget`. The status part of `agents/status_test.go` moves into `agents_test.go`.
- Create `app/runtime/workloads/usecases/fakestore/`, holding the fakes for statuses, platform, agents, operations, deployments and services.
- `git mv` `app/services/deploy/usecases/agents` → `app/services/deploy/usecases/execution`. That is the package `execution`, and `AgentsUsecase` becomes `ExecutionUsecase`, without the moved methods.
- Modify:
  - `app/services/deploy/usecases/fakestore/{fakestore,runtime,operations}.go`: delete what moved.
  - `app/services/deploy/usecases/deployments/{deployments,remove}.go` and `remove_test.go`: drop `DeleteRuntime` and `ForgetRuntime`.
  - `cmd/controlplane/modules/{deploy,web,catalog}.go`: new import paths and constructors, so the build holds.

**Interfaces:**
- Consumes the Task 1 packages.
- Produces, in package `usecases/workloads`:
  - The `Deployments` port is `{ Live(...) (entities.LiveDeployment, bool, error); Deploying(...) (bool, error); AllLive(ctx) ([]entities.LiveDeployment, error) }`, and `repositories/deploy.Running` satisfies it.
  - The `Specs` port returns `entities.Spec`.
  - `func NewWorkloadsUsecase(cfg, store Store, services ServiceLookup, meter Meter, operations Operations, deployments Deployments, specs Specs, authz Authorizer, publisher Publisher, authors Authors) WorkloadsUsecase`. The methods are the same as `RuntimeUsecase`'s today, including the operations sweeper.
- Produces, in package `usecases/agents`:
  - `func NewAgentsUsecase(store Store, services ServiceLookup) AgentsUsecase`
  - `Heartbeat(ctx, name, version string) error`
  - `Agents(ctx) ([]entities.Agent, error)`
  - `ReportStatus(ctx, agent string, at time.Time, snapshots []entities.Snapshot) error`
  - `Forget(ctx, serviceID string) error`, which calls `DeleteStatuses`.
- Produces, in package `usecases/platform`:
  - `func NewPlatformUsecase(store Store) PlatformUsecase`, holding `Component` and `ReportPlatform(ctx, agent string, at time.Time, c entities.PlatformComponent) error`.
- Produces, in package `app/services/deploy/usecases/execution`:
  - `func NewExecutionUsecase(cfg, store Store, services ServiceLookup, configs ConfigResolver, queues QueueAccess, databases DatabaseAccess, publisher Publisher) ExecutionUsecase`
  - Its methods are `Claim`, `Report`, `Finish`, `Desired`, `Drift` and `Sweep`.
  - Its `Store` port loses `TouchAgent`, `SaveRuntime`, `SavePlatform` and `Agents`.

- [ ] **Step 1: Write the failing tests.**
  - `usecases/agents/agents_test.go`:
    - `Test_Forget_DeletesTheServiceStatuses`: save statuses for `s3/dev` and `s4/dev`, call `Forget(ctx, "s3")`, and only `s4/dev` is left.
    - `Test_Heartbeat_TouchesTheAgent`.
  - In the moved `ceiling_test.go` and `operations_test.go`, express the `live(...)` helper through `fakestore.Store.Deployments`, with entries `{ServiceID, Environment, Removal, Active}`. `Test_Restart_LiveDeploymentIsARemoval_Conflict` uses `Removal: true`.
- [ ] **Step 2: Run** `go test ./app/runtime/workloads/usecases/...`. Expected: FAIL to compile, constructors missing.
- [ ] **Step 3: Move, rename and split as listed.** Repoint the `modules` wiring:
  - `runtime.Deployments` ← `repositories/deploy.NewRunning(mysql.DeploymentRepository)`.
  - The web overview and the agents page ← the workloads `AgentsUsecase`.
  - The platform and services pages ← the workloads `PlatformUsecase`.
  - Deploy's `agentapi` handler splits its `Agents` port, for now, into:
    - `Execution`: `Claim`, `Report`, `Finish`, `Desired`, `Drift`.
    - `Registry`: `Heartbeat`, `ReportStatus`.
    - `Platform`: `ReportPlatform`.
    - `Operations`.

    Its constructor becomes `NewAgentAPIHandler(cfg, execution, registry, platform, operations)`. Task 3 moves the non-execution ports out.
  - The fake `fakestore.Deployment` is `{ServiceID, Environment string; Removal, Active bool}`.
    - `Live` returns the inactive entry for that service and environment.
    - `Deploying` is true when an active entry exists.
    - With no entry, there is nothing live.
- [ ] **Step 4: Run** `go build ./... && go vet ./... && go test -p 1 -count=1 ./...`. Expected: everything passes.
- [ ] **Step 5: Commit** "Move the workload rules to app/runtime/workloads".

### Task 3: Handlers. Split agent API, workloads module, teardown

**Files:**
- Create `internal/agentauth/guard.go` and `guard_test.go`. They hold today's `authenticate`, its errors and `namePattern`, moved from deploy `handlers/agentapi/agentapi.go`.
- `git mv` `app/services/deploy/handlers/runtime` → `app/runtime/workloads/handlers/workloads`.
- Create `app/runtime/workloads/handlers/agentapi/`. `git mv` deploy's `operations.go` and `platform.go` there, move the status half of `status.go` (`snapshotsOf`, `statusOf`), and add `agentapi.go` with the handler and its routes.
- Modify `app/services/deploy/handlers/agentapi/{agentapi,status}.go`. They keep `Claim`, `Events`, `Finish`, `Desired`, `Drift` and `failureOf`, and use the guard.
- Create `cmd/controlplane/modules/workloads.go`. It takes the workload providers, the `operations` sweeper, `RegisterRuntimeRoutes` and the runtime agent routes out of `modules/deploy.go`.
- Modify:
  - `cmd/controlplane/modules/{deploy,catalog}.go` and the composition root that lists modules.
  - `app/services/catalog/repositories/teardown/teardown.go` and its test.
  - `internal/integration/tests/agent_test.go`.
  - `docs/development.md`: the `app/runtime` line gets `incident, observe, workloads`.

**Interfaces:**
- Produces, in package `internal/agentauth`:
  - `type Heartbeat interface{ Heartbeat(ctx context.Context, name, version string) error }`
  - `func NewGuard(cfg config.Config, heartbeat Heartbeat) Guard`
  - `func (g Guard) Check(c *gin.Context)`
  - `func (g Guard) Group(public httpserver.Public) *gin.RouterGroup`, which returns `public.Group("/agent/v1", g.Check)`.
  - `func Name(c *gin.Context) string`
- Produces in deploy: `agentapi.NewAgentAPIHandler(execution Execution)` and `RegisterAgentAPIRoutes(guard agentauth.Guard, public httpserver.Public, h AgentAPIHandler)`. The routes are `POST /claim`, `POST /deployments/:id/events`, `POST /deployments/:id/finish`, `GET /desired` and `POST /drift`.
- Produces in workloads:
  - `agentapi.NewAgentAPIHandler(agents Agents, platform Platform, operations Operations)`
  - `RegisterAgentAPIRoutes(guard, public, h)`, with the routes `POST /status`, `PUT /platform/:name`, `POST /operations/claim` and `POST /operations/:id/finish`.
- Produces, in package `teardown`:
  - `type Workloads interface{ Forget(ctx context.Context, serviceID string) error }`
  - `func NewHost(d Deployments, w Workloads) Host`
  - `func (h Host) ForgetRuntime(ctx context.Context, serviceID string) error` calls `w.Forget`, so decommission's `host` port is unchanged. `Deployments` loses `ForgetRuntime`.
- fx: `agentauth.Heartbeat` ← workloads `agents.AgentsUsecase`. `Workloads()` is added next to `Deploy()` in the composition root.

- [ ] **Step 1: Write the failing tests.**
  - In `internal/agentauth/guard_test.go`:
    - `Test_Check_NoTokenConfigured_NotConfigured`.
    - `Test_Check_WrongToken_401`.
    - `Test_Check_BadName_Invalid`.
    - `Test_Check_Valid_HeartbeatsAndSetsName`: a fake heartbeat records `("vps-1", "1.2.3")`, and `Name(c) == "vps-1"`.
  - Use `httptest`, with a gin engine that registers one route on `Group`.
  - In `agent_test.go`, add `Test_Agent_StatusOnlyCallRefreshesLastSeen`: an agent that only `POST /agent/v1/status` shows a newer `last_seen_at` in `GET /agents` (or the overview row the test suite already reads).
  - Add `Test_Agent_WrongTokenOnRuntimeRoute_401` for `POST /agent/v1/status`.
- [ ] **Step 2: Run** `go test ./internal/agentauth/... ./internal/integration/...`. Expected: FAIL, the package is missing.
- [ ] **Step 3: Move and split the handlers, add the guard and the workloads module, and rewire the teardown.** The `deploy` module no longer imports any `app/runtime` package.
- [ ] **Step 4: Run** `go build ./... && go vet ./... && gofmt -l . && go test -p 1 -count=1 ./...`. Expected: all pass, and `gofmt` prints nothing. Then run `git grep -n 'app/runtime' -- app/services/deploy` and expect no output. Run `git grep -ln 'app/services/deploy' -- app/runtime/workloads` and expect only files under `repositories/deploy/`.
- [ ] **Step 5: Commit** "Split the agent API and wire the workloads module".

### Task 4: Ship

- [ ] Shape the branch with `layered-commits`: the spec commit, then the three layer commits. Push, open the PR and let CI run. Rebase-merge it.
- [ ] Wait for `ci.yml` on main, dispatch `release.yml`, and check that `controlplane-*` runs the new SHA. Check that `/agent/v1/status` traffic still lands: `platform.kalz.one` shows the controlplane card as fresh.
- [ ] Delete the branch and worktree after `git cherry` is clean. Update the excalidraw room `kalzone-domain` with `runtime/workloads`.
