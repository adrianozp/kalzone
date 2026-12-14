# Success scene — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. This plan is an operated experiment, not code; each step records evidence in the ledger.

**Goal:** Run the spec's success scene end to end (traffic spike starves the demo's postgres of CPU, frontend alerts fire, the agent finds and fixes it alone) and one negative scene (a code bug the agent must escalate, not "fix").

**Architecture:** Uses Plans 1–3 as live. The fault is injected only through `chaos-flagd` config revisions and the `chaos-load-generator`, both in team `otel-chaos`.

**Spec:** `docs/superpowers/specs/2026-11-02-self-healing-design.md` (section 8).

## Global Constraints

- Inject faults only with `patchConfig` + `applyConfig` on `chaos-*` services. Never touch otel-demo services by hand during a scene.
- Abort a scene (revert the flag, restore postgres CPU) if `MemAvailable` < 800 MB, host CPU > 90 % for 5 min, or any Plateful alert fires.
- Results go into `docs/superpowers/specs/2026-11-02-self-healing-results.md` (committed), with timings, the Discord report text, the incident record and the audit trail.

## Review Focus

- The flood saturates the VPS instead of postgres: tune flood intensity so postgres throttles while host CPU stays < 80 %.
- Alerts never fire because p95/5xx stay under thresholds: tune postgres `cpu_millis` (start 250, go to 150 or 100) rather than the alert rules.
- The agent resizes the wrong service (e.g. frontend): that is a scene failure to record, not something to correct by hand mid-run.

---

### Task 1: baseline

- [ ] Demo healthy for 30 min: frontend p95, 5xx ratio, postgres CPU and throttling ratio recorded. No alerts firing.

### Task 2: success scene

- [ ] Turn on `loadGeneratorFloodHomepage` (patchConfig chaos-flagd + applyConfig). Note T0.
- [ ] Observe: throttling alert and frontend p95/5xx alerts fire (times), remediator starts one incident (time), agent actions (from audit log), resize to which value, recovery time, Discord report.
- [ ] Turn the flag off; leave postgres at the agent's value; record final state.
- [ ] Success criteria (spec section 8): one incident; the agent reached postgres from the frontend symptom; it raised postgres CPU (≤ 2×) without touching other services; alerts resolved; report has alert, evidence, hypothesis, action, outcome; no flag mentioned.
- [ ] If it fails, record why, tune (prompt wording, thresholds, cpu, intensity) in the right repo through the normal workflow, and rerun; at most 3 runs today.

### Task 3: negative scene

- [ ] Restore postgres `cpu_millis` to 250. Turn on `paymentFailure` (50 %). Expected: checkout 5xx alert fires; agent finds payment errors with no deploy/config change in the otel-demo path and **escalates** without acting; report says it is a code-level failure in payment.
- [ ] Turn the flag off; record.

### Task 4: write up

- [ ] Write the results file; commit; update memory with what worked and what to tune next.
