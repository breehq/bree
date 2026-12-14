# 0009: Organizations are tenants, and the database keeps them apart

**Status:** Accepted, 2026-11-26.

## Context
- Bree will be open source and self-hosted. Most installs serve one company.
- Even within one company there are reasons for several organizations: business units that need a hard wall between them, a staging org, and throwaway orgs for evals. A hosted offering is possible later, though nothing is planned.
- Adding tenancy to a single-tenant codebase later means touching every query, job and cache. Removing it is cheap. We already carry `org_id` on every tenant row (architecture rule 7).
- Scoping only in application code fails open: one query without its `where org_id = ...` leaks another org's data. Bree reads code, conversations and credentials-adjacent state, so a leak like that is the worst failure we could ship.

## Decision
An install hosts any number of organizations. A fresh install creates one, and nothing in the product asks an operator to think about more. Every capability exists the same way for every organization: no feature depends on how many orgs an install has.

**The organization is thin.** It holds an identity, a slug and its Substrate atespace. Everything else hangs off it in its own tables. External workspaces and installations (a Slack workspace, a GitHub App installation, a Linear workspace) are **connections**, one row each. Settings and policy have their own tables. No surface gets columns on `organizations`.

**Postgres enforces the wall**:
- **Composite foreign keys.** Every reference between tenant rows includes `org_id` (`(org_id, principal_id)` references `principals (org_id, id)`). A row can't point at a row in another organization.
- **Row-level security** is enabled and forced on every tenant table. A row is visible and writable only when its `org_id` matches the organization the transaction declared. A transaction that declares none sees nothing and can write nothing.
- **The app never connects as a superuser or a role that bypasses row-level security.** The core refuses to start if it does, or if a table with `org_id` lacks a forced policy.

**The core declares the organization for each process, and `Bree.Repo` passes it to Postgres**:
- A process works either for one organization or for the system. `Bree.Repo` opens each database call with a transaction that sets the declared scope. A call made without a scope raises.
- Entry points declare the scope: the API and MCP controllers for the authenticated organization, and each agent's turn coordinator for its agent's organization.
- **System scope** is only for finding out which organization something belongs to: resolving an API token or a sandbox, creating an organization, and finding agents with work after a restart. Each use is a call to `Repo.system/1`, so the uses are easy to find and review.

**A few tables live outside organizations** and stay small (architecture, Scaling): the global identity of a person who belongs to several organizations, and later routing to cells.

Each organization has its own Substrate atespace (unchanged).

## Consequences
- A missing filter in domain code returns no rows, and a write with a missing or wrong `org_id` fails. Tenant bugs fail closed.
- Every database call runs in a short transaction that sets the scope first. That costs a few extra round trips per call, which is fine at stage 1. Batching a request into one transaction is an option if it shows up in measurements.
- Long-lived processes must not hold a transaction across external calls. Scope is per process. Transactions are per call.
- Tests run as the app's role, so row-level security applies in tests too, and a test can prove that one org can't see another's rows.
- **Production database roles:**
  - Migrations run as the table owner. The app's role is subject to forced policies and has no `BYPASSRLS`.
  - For now, the owner and the app's role are the same, and the policies are forced. Splitting them is a later hardening step.
- **Open:**
  - One company with one Slack workspace may want several organizations. A connection may need to map channels to organizations rather than belong to exactly one.
  - Until there is a global person identity, one human in two organizations is two unrelated principals.
