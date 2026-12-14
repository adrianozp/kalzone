# Remediation agent — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A `remediator` container in the platform stack receives Grafana alerts for `otel-demo` services, runs one Claude Code headless investigation per incident with the Kalzone MCP, and reports to Discord and to Kalzone incidents.

**Architecture:** Go binary `cmd/remediator` in the kalzone repo (same module, same release pipeline, image `adrianozdp/platform-remediator`). It exposes `POST /alerts` (Grafana webhook, bearer secret), keeps an in-memory FIFO of incidents, and for each runs `claude -p` as a subprocess with a generated MCP config (Kalzone `/mcp`, the remediator's own token) and an allow-list of Kalzone tools only. Grafana gets a contact point and a notification-policy child route matching `otel-*` services, with `continue: true` so Discord keeps receiving them.

**Tech Stack:** Go (net/http, os/exec), Node 22 + `@anthropic-ai/claude-code` (pinned version) in the image, Grafana provisioning YAML, Terraform (kalzone-infra).

**Spec:** `docs/superpowers/specs/2026-11-02-self-healing-design.md` (section 5). Depends on Plans 1 and 2 live.

## Global Constraints

- Functions ≤ 20 lines, ≤ 2 nesting levels, **zero comments** everywhere (Go, Dockerfile, YAML, prompt files). No `Co-Authored-By`. One commit per layer, `layered-commits` before the PR.
- The agent runs with `--allowedTools` limited to Kalzone MCP read tools plus `rollbackDeployment`, `pauseQueue`, `resumeQueue`, `restartService`, `resizeService`, `getOperation`, `wait`, `createIncident`, `finishIncident`, `queryMetrics`, `searchTraces`, `getTrace`. **No Bash, Edit, Write, WebFetch, WebSearch, Task.**
- Kalzone token `remediator`: scopes `read`, `logs`, `remediate`, `protected`; bypass; team **otel-demo only**. Created by the user in the browser (bypass is only granted there).
- Claude auth: `CLAUDE_CODE_OAUTH_TOKEN` (user runs `claude setup-token`). `ANTHROPIC_API_KEY` must work instead with no code change.
- Budget: at most **2 actions per incident**; wait for recovery after each; undo own action if worse; escalate otherwise.
- One incident at a time. A run has a hard timeout of **15 minutes**.
- Prompt never mentions flags, flagd, chaos or the load generator.

## Review Focus

- Grafana resends the same firing group every `group_interval`: the remediator must not start a second run for an alert group whose incident is running or finished less than 30 minutes ago (dedupe on Grafana's `groupKey`).
- `claude -p` exits non-zero on quota/auth: the remediator posts "remediation agent unavailable" with the alert summary within a minute, and finishes the Kalzone incident as `failed`.
- The agent forgets `finishIncident`: after the run the remediator reads the incident; if still `investigating`, it finishes it as `failed` with the run's last output and posts to Discord.
- Webhook without the bearer secret → 401, no run.
- Remediator restarts mid-run: the queued alerts are lost (accepted), but a running incident must not stay `investigating` forever — on start, the remediator finishes any `investigating` incident it created (token id match) as `failed` ("remediator restarted").

---

### Task 1: webhook, dedupe and queue

**Files:** Create `cmd/remediator/main.go`, `internal/remediator/{webhook.go,queue.go,incident.go}` + tests.

**Interfaces:**
- `type Alert struct{ Name, Service, Summary string; Labels map[string]string; StartsAt time.Time }`
- `type Incident struct{ GroupKey string; Alerts []Alert; Received time.Time }`
- `func (q *Queue) Offer(i Incident) bool` — false when `GroupKey` is running, queued, or finished < 30 min ago.
- `func ParseGrafana(body []byte) (Incident, bool, error)` — only `status: firing` groups produce an incident; service derived from label `app` (traefik rules) or `name` minus `-blue|-green` (container rules).
- [ ] Tests: firing payload parsed (use a real Grafana webhook payload saved as testdata); resolved ignored; duplicate groupKey refused; 30-min window; 401 without bearer. FAIL → implement → PASS → commit.

### Task 2: the run

**Files:** `internal/remediator/{run.go,mcpconfig.go,prompt.md,report.go}` + tests with a fake `claude` binary.

**Interfaces:**
- `func (r Runner) Run(ctx context.Context, i Incident) Outcome` with `Outcome{Status string /* fixed|escalated|failed|unavailable */; Report string; IncidentID string}`.
- argv: `claude -p <prompt> --output-format json --mcp-config <file> --allowedTools <list> --model <REMEDIATOR_MODEL, default sonnet> --max-turns 60`, env with `CLAUDE_CODE_OAUTH_TOKEN` or `ANTHROPIC_API_KEY` passed through, working dir an empty temp dir, context timeout 15 min.
- `prompt.md` (embedded) contains: the alert(s) as JSON; the investigation method (start at the alerting service, use searchTraces/getTrace/queryMetrics/getRuntime/listLogs/listDeployments/listRevisions to find the cause service, list recent changes); the allowed actions and the "never" list; the 2-action budget with wait-and-verify; "create the incident first with createIncident (team otel-demo, environment prod, services, alert), finish it last with finishIncident with the report"; the report format (alert, evidence, hypothesis, actions, outcome, time to recovery). It must not mention flags.
- [ ] Tests: argv exact (no Bash in allowed tools); timeout kills the process and yields `failed`; exit with auth/quota text yields `unavailable`; JSON result parsed into the report. FAIL → implement → PASS → commit.

### Task 3: reporting and safety nets

**Files:** `internal/remediator/{discord.go,kalzone.go}` + tests.

- Discord post (existing webhook URL) for every outcome; `unavailable` uses title "Remediation agent unavailable".
- After each run: `GET /api/v1/incidents/<id>`; if `investigating` → `PATCH` it `failed` with the run output. On start: list `investigating` incidents of team otel-demo created by this token and fail them ("remediator restarted").
- [ ] Tests against an httptest Kalzone and Discord. FAIL → implement → PASS → commit.

### Task 4: image and release

**Files:** `Dockerfile` (new target `remediator`: `node:22-alpine` + `npm i -g @anthropic-ai/claude-code@<pinned>` + the Go binary), `.github/workflows/release.yml` (build/push `adrianozdp/platform-remediator:<sha>`).
- [ ] `docker build --target remediator .` locally; `docker run … claude --version` prints the pinned version. Commit.

### Task 5: platform wiring (kalzone-infra)

**Files:** `stack/compose.platform.yml` (service `remediator`, network `plateful`, no Traefik labels, `mem_limit: 512m`, env `REMEDIATOR_SECRET`, `KALZONE_URL=http://controlplane:8080`, `KALZONE_TOKEN`, `CLAUDE_CODE_OAUTH_TOKEN`, `DISCORD_WEBHOOK_URL`), `stack/grafana/provisioning/alerting/contact-points.yml` (contact point `kalzone-remediator`, webhook `http://remediator:8080/alerts`, authorization bearer, `disableResolveMessage: false`), notification policies (child route `matchers: [app=~"otel-.*"]` and a second with `name=~"otel-.*"`, `continue: true`, `group_by: ['grafana_folder']`, `group_wait: 30s`, `group_interval: 5m`), `terraform/variables.tf` + tfvars (`remediator_secret`, `remediator_kalzone_token`, `remediator_claude_token`, `platform_remediator_image`).
- [ ] **User actions (stop and ask):** create the Kalzone token `remediator` in the browser (scopes above, team otel-demo, bypass, 1-year expiry) and run `claude setup-token`; put both in tfvars.
- [ ] `make test`/e2e for infra; PR; merge; apply (tfvars backup first).

### Task 6: end-to-end check

- [ ] Send a synthetic firing alert for `otel-frontend-proxy-prod` to the remediator from inside the network: an incident is created, the agent investigates (healthy system), finishes `escalated` or `fixed: nothing to do`, Discord gets the report, no action taken (audit log shows only reads for token `remediator`).
- [ ] Invalidate the Claude token temporarily (wrong env, recreate container): Discord gets "remediation agent unavailable"; restore.
- [ ] Update memory.
