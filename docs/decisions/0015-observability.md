# 0015: Everything is observable, by people and by agents

**Status:** Accepted, 2026-11-26.

## Context
- Bree is agent-first for the teams that use it, and the software factory that builds Bree is agent-first too. Agents write, debug and operate Bree. They need to answer "what happened?" as quickly as a person with a dashboard, and at scale.
- Today the answers are scattered across pod logs, Substrate's per-sandbox logs, the core's audit table and our own console. Debugging one sandbox that failed to start meant reading raw JSON out of a single worker pod's log.
- Bree is self-hosted and open source. Its observability can't depend on a hosted vendor.

## Decision
**Anything important is a structured log line, and every log is queryable.**

- **Shape.** Every component logs JSON lines with `time`, `level`, `msg` and `component`, plus every correlation key it has:
  - `org_id`, `principal_id`, `user_id`, `conversation_id`, `agent_id`, `task_id`, `turn_id`;
  - `environment`, `build_id`;
  - `sandbox` (`<atespace>/<name>`), `request_id`;
  - `trace_id` and `span_id`, named as OpenTelemetry names them for non-OTLP logs. Substrate already does this.
- **Values.** Log decisions and outcomes, not just errors: policy decisions, authentication, provisioning, credential resolution, build steps, cache hits and misses.
- **Never log secrets.** No secret values, tokens or credentials. Log references and IDs instead.
- **The audit log is separate.** It stays the record of who did what (rule 8). Logs are for operating and debugging the system, and the two share IDs so you can move from one to the other.

**The stack is open source and runs in the cluster:**
- **Collection: the OpenTelemetry Collector.** It reads every pod's logs, Substrate's included, keeping the Kubernetes labels and Substrate's actor labels. It also takes OTLP from our own services.
- **Logs: VictoriaLogs.**
  - It's a single binary under Apache-2.0, so it's easy to self-host.
  - It handles high-cardinality fields such as sandbox, turn and org IDs without an index-per-label penalty.
  - LogsQL queries any field.
  - Its HTTP API is simple enough for an agent to call directly.
- **Metrics and traces come later, behind the same collector.** Instrumentation uses OpenTelemetry now, so choosing those backends later changes no application code.

**Agents query it the way people do.** Querying is a command (`bin/dev logs '<query>'` in dev) and an HTTP API, documented where coding agents look (AGENTS.md). Later the same queries become tools on Bree's platform MCP, so Bree can investigate its own failures (the self-improvement loop).

**We build it as it helps.** Each piece lands when it makes debugging easier, starting with log collection and querying in the dev cluster. A new feature isn't done until its important events are logged with their correlation keys.

## Consequences
- **One query for one story.** "Why did this agent fail to start?" becomes a single query across the core, the runner, bree-egress, the builder and Substrate, joined by sandbox, turn or trace ID.
- **Cost.** Collection and storage take resources in every install. Retention and volume settings are part of the operator's configuration.
- **Discipline.** Log lines are an interface. Field names stay stable, and a test or a lint checks that important events carry their keys.
- **Open:**
  - The metrics and traces backends.
  - Retention defaults.
  - Who in a customer's organization can query which logs. Organization-scoped log access for customers is a product feature to design later.
