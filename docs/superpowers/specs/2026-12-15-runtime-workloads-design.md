# Runtime workloads out of deploy

## Intent

#96 grouped `app/` by the areas of the domain diagram, but `app/services/deploy` went over whole. It still holds what is already running: the agent registry, runtime status, restart and resize, and the control plane's platform component. That half moves to a new context, `app/runtime/workloads`. Afterwards the folders match the diagram's areas, and `deploy` only delivers a release to an environment.

## Decided by the owner

- Each context registers its own agent routes under `/agent/v1`. The token check and heartbeat become a shared middleware. Approach B below.
- Nothing changes from the outside: the URLs, the `pkg/agentapi` contract, the agent binary and the schema stay the same. There is no migration, and it ships as an ordinary blue-green release.

## Approaches

- **A. `runtime` owns the whole agent API.** Its deployment routes call `deploy` through an adapter. `runtime` would then depend on `deploy` down to the HTTP layer, and running a deployment would pass through another context.
- **B. Each context registers its own agent routes.** Chosen. `runtime` reads three things from `deploy` through an adapter, and `deploy` does not see `runtime` at all.
- **C. Leave the agent API in `deploy` and move only the readers.** Discarded: two contexts would write and read the same tables.

## Boundary

### `app/runtime/workloads` (new)

- **entities:**
  - `Agent`.
  - Runtime state: `RuntimeStatus`, `Snapshot`, `RuntimeView`, `Usage`, `StaleAfter`.
  - Operations: `Operation` with its kinds and statuses.
  - Platform: `PlatformComponent`, `PlatformRelease`, `PlatformContainer`, `PlatformDeploy`, `IsPlatformComponent`.
  - Its own `ServiceRef` (ID, Slug, Decommissioning) and `Spec`, holding only the limits that resize and the ceiling read.
  - Its own health-log clip, which today borrows `Failure.Clipped`.
- **usecases:**
  - `workloads`, which is today's `usecases/runtime`: status, restart, resize, operation, claim and finish operation, and the operations sweeper.
  - `platform`: component read, plus `ReportPlatform`.
  - `agents`: `Heartbeat`, `Agents`, `ReportStatus`, plus `Forget(serviceID)` for the service teardown.
- **handlers:**
  - `workloads`: today's `handlers/runtime`, with its `/api/v1` routes unchanged.
  - `agentapi`: `POST /status`, `PUT /platform/:name`, `POST /operations/claim`, `POST /operations/:id/finish`.
- **repositories:**
  - `mysql`: the tables `agents`, `runtime_statuses`, `runtime_operations` and `platform_components`.
  - `metrics` and `author` move over, because only the runtime half uses them.
  - `catalog` and `envconfig` (`CurrentSpec`, `ReviseResources`) are runtime's own copies, because `deploy` keeps using its own.
  - `deploy`: reads `Active`, `LatestSucceeded` and `AllLive`, mapped to a small runtime type. It is wired to deploy's `mysql.DeploymentRepository`, as `resources/database/repositories/deploy` already is.

### `app/services/deploy` (stays)

- **entities:**
  - `Deployment`, `Status`, `Trigger`, `Strategy`, `Event`.
  - `Failure` with its hints and `Clipped`.
  - `Summary`, `Phase`, `ServiceRef`, `ReleaseRef`.
  - `RuntimeSpec`, `ResolvedConfig`, `Workload`, `Desired`, `Drift`.
- **usecases:**
  - `deployments`, which loses `ForgetRuntime`.
  - `agents`, renamed to `execution`: `Claim`, `Report`, `Finish`, `Desired`, `Drift` and the deploy sweeper. `Heartbeat`, `Agents`, `ReportStatus` and `ReportPlatform` leave.
  - `autodeploy` and `announce`.
- **handlers:**
  - `deployments`.
  - `agentapi`: `POST /claim`, `POST /deployments/:id/events`, `POST /deployments/:id/finish`, `GET /desired`, `POST /drift`.
- **repositories:**
  - `mysql`: `deployments`, `deployment_events` and the schedule. It loses the agent, status, operation and platform code.
  - The other adapters stay as they are.

### Shared agent check

`internal/agentauth` holds the middleware that sits in `AgentAPIHandler.authenticate` today. It does the following:

1. Compares the bearer token with `cfg.Agent.Token`.
2. Checks the `X-Agent-Name` pattern.
3. Calls a `Heartbeat` port.
4. Sets the agent name, which `agentauth.Name(c)` reads.

Both `agentapi` handlers register `public.Group("/agent/v1", guard)`. fx provides one guard, and its `Heartbeat` is the runtime `agents` usecase.

### Callers outside

- **The catalog teardown** calls `deploy` for `Remove`, and calls runtime `agents.Forget` through a new port where it called `ForgetRuntime` before.
- **Web:**
  - The overview takes `Agents` from runtime.
  - The platform and services pages take `Component` from runtime.
  - The environment and status pages keep `deploy`.
- **fx:**
  - A new `modules/workloads.go` takes over the runtime providers, the operations sweeper and its routes.
  - `modules/deploy.go` keeps the rest.
- **Integration test `agent_test.go`:** keeps its scenarios. Only its imports follow the moved repository and entities.
- **`docs/development.md`:** the `app/runtime` line lists `incident, observe, workloads`.

## Constraints

- Every commit builds, and every test passes on it.
- After the split, `deploy` imports nothing from `app/runtime`. `runtime/workloads` reaches `deploy` only through `repositories/deploy`.
- Neither context touches the other's tables.

## Non-goals

- Changing the agent binary, an URL, `pkg/agentapi` or the schema.
- New behavior, renamed tables, or any further split inside `deploy`.

## Calls made while writing

- The context is named `workloads`.
- Deploy's leftover `agents` usecase is renamed `execution`, so it is not confused with the runtime agent registry.
- `ServiceRef` and the health-log clip are duplicated in runtime rather than shared from `deploy`.

## Left to the plan

File names, the commit order within the storage → rules → handlers layers, and how the shared `fakestore` splits between the two contexts.
