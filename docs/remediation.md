# Remediation

An agent that answers an alert fixes things with reversible actions only, and records
what it did as an incident.

## The `remediate` scope

A token with `remediate` can roll back a deployment, pause or resume a queue, restart
a service's container, resize it, and open and close incidents. It cannot deploy a
release, change config or secrets, create or delete anything, or purge dead letters.
`deploy` also allows rollback, restart and resize, and `services` also allows pausing
a queue.

The token's owner still needs the role: `dev` on dev, `maintainer` on a protected
environment such as prod. On prod a remediation needs `protected`, and without bypass
it becomes a change request like any other prod change. Incidents are not gated by
approval.

## Restart and resize

- `POST /api/v1/runtime/:service/:env/restart` (`restartService`) restarts the live
  container without redeploying.
- `POST /api/v1/runtime/:service/:env/resize` (`resizeService`, body `cpu_millis`,
  `memory_mb` or both) changes the live container's limits in place, without
  recreating it.
- Both answer `202` with an operation; `GET /api/v1/operations/:id` (`getOperation`)
  shows it, and `?wait=` waits until it is `succeeded` or `failed`.
- Both answer `409` when nothing runs in that environment or a deployment is in
  progress there.
- A resize grows a limit to at most twice its current value, within the config
  bounds (50 to 4000 millicores, 32 to 4096 MB). CPU stays under
  `PLATFORM_WORKLOAD_MAX_CPU_MILLIS`, and the memory limits of all workloads stay
  under `PLATFORM_WORKLOAD_MEMORY_BUDGET_MB`; 0 turns either check off.
- A service with `cpu_millis` 0 runs without a CPU limit, and a resize cannot grow
  one: set `cpu_millis` with `patchConfig` first.
- The host agent runs the operation with `docker restart` or `docker update`. A resize
  writes a config revision only after the agent reports success, so the next deploy
  keeps the new limits. An operation no agent picks up within 5 minutes fails, and one
  still running after 10 minutes fails too.

## Incidents

- `POST /api/v1/incidents` (`createIncident`, scope `remediate`, body `service`,
  `environment`, `alert` and optionally `services`) opens an incident for the alerting
  service as `investigating`. `services` names other services involved, each one the
  token's owner has a role on.
- `PATCH /api/v1/incidents/:id` (`finishIncident`, body `status`, `report`, `actions`)
  closes it once as `fixed`, `escalated` or `failed`. The report holds at most 16 KiB,
  and `actions` at most 20 entries of 500 characters.
- `GET /api/v1/incidents` (`listIncidents`, filters `service` and `status`) and
  `GET /api/v1/incidents/:id` (`getIncident`) need `read`. An incident shows to
  whoever has a role on its service, and to platform admins.
- Opening and closing an incident needs the same role as a remediation on that
  service and environment. Both are in the audit log.

## The remediator

`cmd/remediator`, built into `adrianozdp/platform-remediator`, runs the agent. Grafana
posts alert groups to `POST /alerts` with `Authorization: Bearer <REMEDIATOR_SECRET>`.
Each firing group runs `claude -p` once, one group at a time, in an empty directory
with no built-in tools and only the Kalzone MCP tools: the reads, the remediation
actions, `wait`, `createIncident` and `finishIncident`. The prompt is
`internal/remediator/prompt.md`. A group already queued or running, or finished in
the last 30 minutes, is not run again; resolved groups start nothing.

After each run the remediator closes as `failed` any incident its token opened and
the agent left `investigating`. If the agent opened none, it records one as `failed`
with the reason. It then posts each incident's status and report to Discord. When
Claude refuses the credential or the account is over its limit, the post says
"Remediation agent unavailable". On start it fails the incidents its token left
open before a restart.

Its token needs `read`, `logs`, `remediate` and `protected`, from an owner who is
`maintainer` on the services it may act on, and should name those services. With
bypass it acts alone on prod. Without it, a prod action becomes a change request: the
agent escalates with the approval link, and nobody checks the alert again after the
approval.

| Variable | Default | Purpose |
|---|---|---|
| `REMEDIATOR_SECRET` | | bearer Grafana sends |
| `REMEDIATOR_KALZONE_URL` | | control plane base URL; the MCP is at `/mcp` |
| `REMEDIATOR_KALZONE_TOKEN` | | the remediator's Kalzone token |
| `REMEDIATOR_DISCORD_WEBHOOK_URL` | | where reports go; empty sends none |
| `CLAUDE_CODE_OAUTH_TOKEN` or `ANTHROPIC_API_KEY` | | Claude credential, from `claude setup-token` or the console |
| `REMEDIATOR_MODEL` | `sonnet` | model for the run |
| `REMEDIATOR_MAX_TURNS` | `60` | turns per run |
| `REMEDIATOR_RUN_TIMEOUT` | `15m` | a run is stopped and failed after this |
| `REMEDIATOR_CLAUDE` | `claude` | the Claude Code binary |
| `REMEDIATOR_ADDR` | `:8080` | listen address |

Every secret above can also come from a file: put its path in `<NAME>_FILE`.
