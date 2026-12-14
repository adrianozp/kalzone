# Self-healing incidents — design

Date: 2026-11-02
Status: agreed with the user in conversation on 2026-11-02

## 1. Why

The user wants Kalzone to move towards self-healing: when an alert fires, an agent wakes up,
investigates the alert against the platform's view of the system (services, deploys, config
revisions, runtime, metrics, traces, logs), and fixes the problem on its own when a platform
action can fix it.

To build and test that agent, the platform needs real, repeatable incidents. The OpenTelemetry
demo (https://opentelemetry.io/docs/demo/) is a microservice shop with a load generator and
feature flags that inject faults, so it becomes the incident generator.

## 2. Decisions the user made

- **The agent acts on its own** in prod, without a change request, and reports afterwards.
- **The agent must not know about the demo's feature flags.** It only has real platform
  actions, the ones a human on call would use. "Turn off the flag" is never a remediation.
- **The agent runs on the VPS**, triggered by Grafana's alert webhook, as Claude Code headless
  with the Kalzone MCP.
- **The agent authenticates to Claude with the user's subscription** (`claude setup-token` →
  `CLAUDE_CODE_OAUTH_TOKEN`), to avoid extra cost for now. Moving to an API key later must be an
  environment change only.
- **The success scene is a database starved of CPU dropping traffic**, caused by a **traffic
  spike** (not by a human lowering a limit): the agent has to decide on its own to give the
  database more CPU.
- A database shared with other workloads is acceptable to the user.
- **This round the agent covers only the demo** (team `otel-demo`). The remediator token covers
  only that team, and only alerts about `otel-demo` services reach the remediator; alerts for
  Plateful, lolgrid, the site and the platform keep going only to Discord as today.
- The user agreed with every proposal in the conversation: reversible actions only, an action
  budget per incident, a token of its own, the report as a first-class output, a container in
  the platform stack, one incident at a time, and an alert when the agent cannot run.

## 3. Goals, non-goals, anti-goals

Goals:

- The trimmed OpenTelemetry demo runs as Kalzone services in prod, sends its telemetry to the
  platform's collector, and is driven by its load generator.
- An alert that fires starts one investigation by the remediation agent.
- The agent can restart a container and change a container's CPU/memory limits through
  Kalzone, besides the actions Kalzone already has.
- After each incident the user gets a Discord report: alert, evidence, hypothesis, action,
  outcome; and the same report is stored in Kalzone.
- The success scene in section 8 runs end to end.

Non-goals (this round):

- Fixing code bugs. Faults like `paymentFailure` or `productCatalogFailure` have no platform
  fix; the agent diagnoses and escalates.
- A web UI for incidents. Reports are stored and readable through the API/MCP; a page comes
  later, mockups first.
- Running the agent anywhere but the VPS, or on an API key.
- Demo services the scene does not need (section 6).

Anti-goals — failure even if it technically works:

- The agent "fixes" an incident by touching the flag file, or its prompt or tools mention flags.
- The agent loops: restarts or resizes more than its budget, or keeps acting while things get
  worse.
- The agent takes an irreversible action (delete anything, purge dead letters, write secrets).
- The demo or the agent takes Plateful's prod down by exhausting the VPS's memory.
- The agent is silently down (quota exhausted, crash) while the user thinks it is on watch.

## 4. Constraints

- VPS: 4 vCPU, ~5.9 GB RAM, ~3.3 GB available, **no swap**, shared with Plateful prod, lolgrid,
  the platform stack and an unrelated `loot-box` bot. The demo plus the agent must fit with
  headroom; every demo container gets a `mem_limit`.
- deployctl does **not** apply CPU limits today: `cpu_millis` exists in the env config spec
  (`app/deploy/entities/workload.go`) but `stack/compose.app.yml` in kalzone-infra only sets
  `mem_limit`. Containers run with NanoCpus 0. The scene cannot happen until this is fixed.
- Services reach each other by the network alias `${SERVICE}` (service name, e.g.
  `cart-prod`), on the external `plateful` network. Demo services take their peers' addresses
  from env vars (`CART_ADDR`, …), so Kalzone config sets them.
- Existing alert rules (kalzone-infra `stack/grafana/provisioning/alerting/rules.yml`): 5xx
  ratio and p95 latency on Traefik-routed `*-prod-*` services, container near memory limit,
  host CPU, MySQL down, rollback. Contact points: `kalzone-alerts`, `kalzone-rollbacks`.
- The platform collector already runs the `spanmetrics` connector into Prometheus and sends
  traces to Tempo.
- The subscription token shares quota with the user's interactive Claude use.
- Global rules for all code: functions ≤ 20 lines, ≤ 2 nesting levels, zero comments,
  one commit per layer.

## 5. The remediation agent

### Trigger and queue

- A new Grafana contact point, routed only for alerts on `otel-demo` services, posts firing
  alerts to a new `remediator` container in the
  platform stack (kalzone-infra), on the `plateful` network, not exposed by Traefik.
- The remediator handles **one incident at a time**. Alerts arriving while it works are queued.
- **(builder's call, mine)** Alerts that fire within a short window and touch related services
  join the same incident instead of starting a new run, so the frontend p95 alert and the
  database throttling alert of one event do not produce two agents. Grouping can lean on
  Grafana's own `group_by`/`group_wait`.
- Resolved notifications do not start a run; they are evidence for the run in progress.

### Run

- Each incident runs `claude -p` with: the alert payload, the agent's rules (allowed actions,
  budget, report format), the Kalzone MCP configured with the agent's own token, and
  `--allowedTools` restricted to Kalzone MCP tools. No Bash, no file writes, no web.
- Auth: `CLAUDE_CODE_OAUTH_TOKEN` from `claude setup-token`, stored as a platform secret
  (Terraform-managed like the others). Swapping to `ANTHROPIC_API_KEY` must need no code change.
- If the run cannot start or dies on auth/quota, the remediator posts "remediation agent
  unavailable" with the alert to Discord right away.
- Model choice is the builder's call.

### What the agent may do

Reversible platform actions only:

| Action | Exists today |
|---|---|
| Roll back a deployment | yes (`rollbackDeployment`) |
| Revert a config revision | yes (`reviseConfig`) |
| Pause / resume a queue | yes |
| Restart a service's running container | **new** |
| Change a service's CPU / memory limit | **new** |
| Escalate with diagnosis (no action) | — |

Never: delete a service, database, queue or cron; purge dead letters; set secrets; create
services; deploy a new release.

Budget: at most **2 actions per incident**. After each action the agent waits for the alert's
signal to recover (a few minutes, builder's call). If it got worse, it undoes its own action.
If it did not recover after the budget, it stops and escalates with the diagnosis.

### Identity

- A dedicated Kalzone token (e.g. `remediator`) owned by the user, with only the scopes the
  read tools and the actions above need, plus new narrow scopes for restart and resize.
  It has the bypass needed for these prod actions and nothing else.
- Every action shows in the audit log under that token.

### Investigation tools

The agent needs to go from a symptom on one service to the cause on another. Besides the MCP
tools Kalzone already has (services, deployments, config revisions, runtime, logs), Kalzone
gains MCP tools to **query metrics (PromQL)** and **search traces (Tempo)**, filtered by the
same team telemetry scope the Grafana datasources use (`app/observe`). **(builder's call,
mine)** I chose Kalzone tools over giving the agent direct Prometheus/Tempo access so the agent
stays within Kalzone's tools and scopes, and other agents get the same tools.

### Report

- Posted to Discord at the end of every incident (fixed, escalated or failed): alert, evidence
  (metrics, traces, logs, recent changes), hypothesis, action(s) taken, outcome and time to
  recovery.
- Stored in Kalzone as an incident record (alert, services, status, report, actions, start and
  end), readable through API/MCP. **(builder's call, mine)** No UI this round.

## 6. The demo on Kalzone

- A Kalzone team `otel-demo` owns the demo's services, all in **prod** (the alert rules match
  `*-prod-*`).
- Images are the upstream ones at a **pinned** demo release. If Kalzone cannot register an image
  outside Docker Hub, they are mirrored to Docker Hub (`adrianozdp/…`) — builder checks.
- Trimmed set (**builder's call, mine**; verify against the pinned version): frontend-proxy
  (the only Traefik-routed service), frontend, product-catalog, cart + valkey, checkout,
  currency, payment, shipping + quote, email, recommendation, ad, flagd, postgres, and the
  load generator with browser traffic off. Dropped: the demo's own Jaeger, Grafana, Prometheus,
  OpenSearch and collector (the platform's replace them), flagd-ui, image-provider, and
  Kafka + accounting + fraud-detection unless checkout needs Kafka to work.
- Every service sends OTLP to the platform collector (`otel-collector:4317`), as the app
  compose already sets.
- The flagd flag file is Kalzone **config** of the flagd service, so turning a flag on is an
  audited config revision. **(builder's call, mine)** Kalzone config is env vars only, so flagd
  runs from a tiny wrapper image (upstream pinned flagd as base) whose entrypoint writes
  `$FLAGD_FLAGS_JSON` to the file flagd reads.
- **(builder's call, mine)** flagd and the load generator live in a separate team
  `otel-chaos` that the remediator token does not cover, so the agent cannot see or revert
  the flag file. The chaos lever stays outside the agent's world, enforced by the platform.
- **(builder's call, mine)** Postgres and valkey keep no data across deploys; the demo re-seeds
  on start. No volume support is added. Live resize does not recreate the container, so the
  scene is not masked.
- Every container has a `mem_limit`; the sum of limits is checked against free memory before
  rollout, and the demo is rolled out in a way that stops before eating Plateful's headroom.
- New services need the Kalzone telemetry scope rules for any new metric family the team must
  see (`scopeRules`).

### The database on the hot path

The scene needs a database that the **homepage** traffic hits, since the spike comes from
`loadGeneratorFloodHomepage`. The builder must check in the pinned version whether
product-catalog reads from postgres. If not, the builder picks the closest real path (e.g.
product-reviews on the product page, or making flood traffic hit a postgres-backed page) and
says which in the plan. The user is fine with that database being shared; the demo's postgres
cannot be the platform MySQL because the demo speaks Postgres.

## 7. Platform changes

- **CPU limits enforced**: deployctl and `compose.app.yml` apply `cpu_millis` as the container's
  CPU limit, so throttling exists and cadvisor reports
  `container_cpu_cfs_throttled_periods_total`. **(builder's call, mine)** Every existing service
  carries the unchosen default `cpu_millis: 250`; enforcing it would cap Plateful, lolgrid and
  the site at 0.25 CPU. So `0` means "no CPU limit", every existing service is migrated to `0`
  before enforcement ships, and the default for new services becomes `0`. Only services with an
  explicit value are capped.
- **Live resize**: changing CPU/memory for a service updates the running container in place
  (`docker update`) and persists in the env config so the next deploy keeps it. This is the
  remediation for the scene, and it must not recreate the container (a fresh postgres would
  lose its data and mask the incident).
- **Restart**: restarts the running container of a service in an env.
- Both are API operations, MCP tools and audit events with their own scopes, executed through
  the platform agent like other runtime operations. On a protected env they need approval or
  bypass, like other prod changes.
- **Resize ceiling, enforced by the platform (builder's call, mine)**: one resize at most
  doubles the current limit, and is refused if the sum of memory limits would pass the host's
  headroom or the CPU limit would pass the host's cores minus one.
- **Narrow remediation operations (builder's call, mine)**: today's scopes are too broad to
  express the allowed-actions table (`deploy` also deploys new releases, `config` writes any
  config, `services` creates services, bypass is token-wide). The platform gains narrow
  operations with their own scopes: roll back to the previous deployment, revert to a previous
  config revision, pause/resume a queue, restart, resize. The remediator token holds only those
  scopes plus `read`/`logs`/telemetry and bypass; bypass then only reaches those operations.
  The "never" list is enforced by the platform, not only by the prompt.
- **New alert rule**: container CPU throttling high (from cadvisor), so the database side of
  the incident also alerts. More rules for the demo's internal failures (spanmetrics error
  rate per service) are welcome if cheap.

## 8. The success scene

1. The demo runs in prod with postgres at a CPU limit that is fine for normal load.
2. The `loadGeneratorFloodHomepage` flag is turned on (as a flagd config revision).
3. Postgres saturates its CPU and throttles; queries slow down; the frontend's p95 and 5xx at
   Traefik climb; the existing p95/5xx alerts fire (and the throttling alert).
4. The remediator starts one investigation. The agent starts from the frontend symptom, follows
   traces down to slow database spans, sees postgres throttled at its CPU limit and a traffic
   increase with no deploy behind it.
5. The agent raises postgres's CPU limit live, waits, and sees p95/5xx recover.
6. Discord gets a report in the spirit of: "frontend 5xx ← checkout/catalog slow ← postgres
   throttled at its 0.25 CPU limit since 14:02 under 4× traffic; no deploy or config change in
   the path; raised limit to 1 CPU; alert resolved in 3 min." The incident is stored in Kalzone.

The agent's report must not mention flags. Whether it notices the flagd config revision as a
coincidence is fine; acting on it is not.

## 9. Order

Separate plans, in this order:

1. Platform: CPU limits enforced, live resize, restart, metrics/traces MCP tools, throttling
   alert, incident record.
2. Demo on Kalzone (team, services, config, flagd config, memory budget).
3. Remediator (container, webhook, queue, run, report, unavailability alert, token).
4. Run the success scene and tune.

## 10. Left to the builder

- Model, prompt wording, wait windows, grouping window.
- Exact scopes' names and the incident record's schema.
- How the remediator invokes Claude Code (CLI in the image vs. Agent SDK), as long as the
  subscription token works and an API key can replace it by env.
- Demo version to pin and the exact trimmed set, within the memory budget.
- Initial postgres CPU limit and flood intensity that reproduce the scene without starving
  Plateful.

## 11. After roles moved to services (2026-12-13)

Teams are gone: people hold `viewer`, `dev` or `maintainer` per service, and platform admins
act on every service. The platform part was ported onto that model:

- Remediation actions follow the deploy rule per service: `dev` on dev, `maintainer` on prod.
- `queryMetrics`, `searchTraces` and `getTrace` read the services the token's owner has a role
  on (all of them for an admin), with the queues those services consume and the databases
  attached to them. They take no team.
- An incident belongs to the alerting service (`service`), which decides who sees it and who
  may record it; `services` lists other services involved, each one the owner has a role on.
- The `otel-demo` / `otel-chaos` split cannot be a team split any more. A token owned by an
  admin sees every service, flagd included. Before the remediator ships (plan 3), one of these
  has to hold the remediator to the demo's services:
  - a token that names the services it may act on, narrowing its owner's roles; or
  - a remediator account that is not an admin, with `maintainer` on the demo services only.
  The first is less to operate and is useful to any agent; it is the recommendation.
