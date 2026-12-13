# Per-service roles instead of teams

## Intent

A Kalzone install is one VPS for one person or a small group and their agents. Teams add an ownership layer that does not fit that shape. The owner wants to give each person a role on each service, with no team in between, and one platform-wide admin role above the services.

## Decided by the owner

- Roles per service per person: `viewer`, `dev`, `maintainer`.
- One general platform admin role: the existing `users.is_admin` flag.
- Teams disappear from the product.

## Calls made while the owner was away

- A person with no role on a service does not see it. Platform admins see and do everything.
- `viewer` reads the service, its releases, deploys, config, logs, metrics, crons, queues, requests and audit events. It changes nothing.
- `dev` has exactly the rights a team `member` has today, on that one service: edit the service, build, and change config, secrets, queues, crons and deploys in unprotected environments.
- `maintainer` has exactly the rights a team `maintainer` has today, on that one service, plus giving and removing roles on it. A non-admin cannot remove or demote the service's last maintainer.
- Any signed-in person creates a service and becomes its maintainer.
- A queue belongs to its consumer service. A cron belongs to its service. Databases become platform-admin resources: creating, editing, adopting, attaching and detaching need an admin, and attaching or detaching also needs the secrets right on the service. A non-admin sees a database only while it is attached to one of their services. The Database resource is blocked later by the SQLite work.
- Change requests are approved by the service's maintainers or an admin. Requests with no service (databases) need an admin.
- Tokens keep their scopes and bypass. They lose the team list and act with their owner's roles. `teams:admin` goes away; managing access through the API needs `services:admin`.
- Invites (password mode) name a service and a role, or nothing for a plain account. Service maintainers invite to their services; admins invite to anything.
- Grafana becomes admin-only, in its main org. Team orgs and the per-team telemetry endpoints go.
- Audit events gain a `service_id`. A person sees events of services they can view and their own events.
- Setup makes the owner an admin and creates no team; the agent token has no team list.
- Transferring a service between teams goes away.

## Data move on kalz.one

Every membership turns into a role on each service its team owns: `maintainer` → `maintainer`, `member` → `dev`. A person's rights on each service stay what they were.

## Rollout

1. Expand release: create `service_roles`, backfill it, give `audit_events` and `account_links` a `service_id`, make every team column optional (`NULL` or a default), stop reading and writing teams. The old control plane still runs on the untouched team tables if the gate rolls back.
2. Contract migration, after the owner's OK: drop `teams`, `memberships`, `services.owner_team_id`, every `team_id`, `access_tokens.team_ids`, and the demo leftovers `teams.is_demo`, `services.simulated`, `users.kind`.

## Non-goals

- Roles per environment: a role covers the whole service; the environment's protection decides what a `dev` may do there.
- Grafana scoping per service.
- Renaming the live `/opt/plateful` layout.

## Progress

- [x] Migration 19: `service_roles` + backfill + optional team columns + `service_id` on audit events and account links
- [x] Access domain (entities, repository, usecases) replacing `app/team`
- [x] authz on services: `Resource.ServiceID`, viewer/dev/maintainer
- [x] actor and identity: visible service IDs instead of teams, tokens without teams
- [x] Domains: catalog, envconfig, release, deploy, queue, cron, database, approvals, audit, observe, onboarding, resources
- [x] Grafana admin-only, team orgs and per-team telemetry removed
- [x] Web: service Access card, People, invites, tokens, services list, overview, nav
- [x] API + MCP: access endpoints and tools, team endpoints, params and fields removed
- [x] Docs
- [ ] Release, verify kalz.one, delete Grafana team orgs
