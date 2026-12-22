# 0042: ClickHouse Observability

**Status:** Proposed, 2026-12-22. Not built: waiting for a sandbox service to verify the points marked below. Follows 0041 (Datadog) and needs its connector tokens. Builds on 0012 (secrets), 0018 (MCP and tool policy) and 0030 (extensions).

## Context
- **ClickHouse Observability** is ClickHouse Cloud's hosted product for logs, traces, metrics and session replays, built on the open-source ClickStack. It was called Managed ClickStack. ClickHouse operates the ingestion backend in the fully managed offering (beta); in the self-managed one the team does.
- As with Datadog, nobody talks to Bree through it. It's a source of tools and of alerts.
- **It has a remote MCP server** at `https://mcp.clickhouse.cloud/clickstack`, separate from ClickHouse Cloud's general one (`/mcp`). MCP must be turned on for the service.
  - **As a person:** OAuth with PKCE (S256) and dynamic client registration, scope `clickstack:access`. Without a service id, requests go to that person's default service.
  - **With an API key,** announced 2026-12-17 for agents that run unattended: HTTP Basic, a required `serviceId`, and the service's Query API endpoint turned on. It covers both offerings. (`clickhouse.com/auth.md` still says OAuth only; it's out of date.)
  - A wrong key isn't an HTTP 401. `initialize` succeeds, and listing or calling tools then answers 200 with "Invalid API key".
  - The key's role needs **View and Manage ClickStack API,** and its IP access must be open to any address.
- **It serves 46 tools** (seen in another MCP client signed in as a person, 2026-12-22). They include raw SQL, and tools that create, change and delete dashboards, alerts and saved searches. Some delete data sources and webhooks (`clickstack_delete_source`, `clickstack_delete_webhook`). The server marks which tools only read.
- **Alert webhooks aren't signed.** A generic webhook has a URL, optional headers and a Handlebars body, with variables for the alert, the firing and its status.
- **Open-source ClickStack** serves the same tools from its own deployment (`/api/mcp`), often at a private address, which the core doesn't call (0018).

## Decision
**The same shape as Datadog (0041): two registrations, a policy that lists reads and asks about writes, and alerts through an extension's connector. This records only what differs.**

### Two registrations
- **`clickhouse`** acts as each person, for front and task agents. **`clickhouse-service`** uses an API key, for work an extension started, with 0041's rule keeping them apart.
- **Both URLs carry `?serviceId=<id>`.** Otherwise two people asking the same question could be answered from different services. A team with staging and production services registers each under its own name.
- **The API key is stored ready to send:** the secret's value is the Base64 of `<key id>:<key secret>`, sent in `authorization` with the prefix `Basic `. 0018 supports that today.
- **A team that doesn't want a standing key** leaves `clickhouse-service` out. An alert's investigation then starts when a person clicks a button, and acts as them. We don't put one person's login behind unattended work.

### The unattended key isn't read-only, so the policy is
- With Datadog, the credential itself can't write. Here the permission a key needs also covers managing alerts and dashboards. The Query API endpoint limits its queries, not those tools.
- **So `clickhouse-service` is `listed`, with read tools only and no asks.** Nobody is there to answer one. Enforcement is Bree's policy, in code, and one layer thinner than Datadog's.
- The key belongs to a role made for it, limited to one service, and expires within a year. Since it can't be limited by address, a leaked key works from anywhere.

### Which tools
- **Reads run, and creating or changing something asks,** as in 0041. **Deleting isn't offered** to any agent: removing a source or a webhook can silence a team's alerts, and it's quick to do in ClickHouse's own UI.
- **The server's read-only marks help an owner write the list; they don't decide it.** They're the server's word about itself (0018).

### SQL
- **Raw SQL is allowed, as a read.** It's how an agent answers what the search tools can't.
- **ClickHouse enforces that it only reads,** not Bree: we don't parse SQL. For a key, the fully managed endpoint is always read-only, and a self-managed one gets a database role that can read the observability tables and nothing else. For a person, it's their own role.
- **If the same service holds other data,** that role is what keeps an agent out of it.

### Alerts
- **A `clickhouse` connector** with 0041's token check, the token in a webhook header.
- **The body template** sends `eventId` (dedupe), `alertId`, `groupKey`, `status`, `title`, `link`, `startTime` and `endTime`. Alert text is shown to people and never used as instructions.
- **One workflow instance per alert and group:** the key is `alertId` with `groupKey`. `resolved` reaches the same instance and ends it, so the next firing starts a new one.

### Why not
- **ClickHouse Cloud's general MCP server.** It manages services and queries any database. Agents need telemetry.
- **A database user and SQL over HTTPS,** as a secret with an egress grant. It loses the investigation tools, the tool policy and per-person access.
- **One "observability" abstraction over both products.** Their tools, queries and permissions differ, and agents read tool descriptions well. The part they share is an extension's, not the core's.

## Consequences
- No core change beyond 0041's. A team that uses both products, or is moving between them, can connect both, and the servers' descriptions tell agents which holds what.
- The fully managed offering is in beta, and the product's name and docs have changed this year. The setup page has to be checked against them at each release.
- Self-hosted ClickStack at a private address isn't reachable. That waits for a decision on private MCP servers, which internal tools need too.
- **Not decided here:** ClickStack as a backend for Bree's own metrics and traces, which 0015 leaves open.

## Build plan
1. 0041's connector tokens.
2. **Site page:** turning MCP on, both registrations, the key's role, the database role, and the policy rules.
3. **The investigation extension takes a second source:** a `clickhouse` connector and its body template, behind the same workflow.

## To verify in a sandbox
1. A real API key through Bree: listing, a search, and what the CLI shows when the key is wrong or revoked.
2. Whether any role narrower than View and Manage ClickStack API is accepted, so the key can't write.
3. That `serviceId` in the URL survives OAuth: the server's metadata names the resource without it.
4. That a write through the SQL tool is refused, as a person and with a key.
5. That the tools marked read-only are, `clickstack_backtest_anomaly_alert` among them, and which tool runs SQL.
6. That `eventId` is unchanged across retries, and whether `resolved` has its own. Whether webhooks are retried at all.

## Sources
Read 2026-12-22: ClickHouse's docs on [ClickHouse Observability](https://clickhouse.com/docs/clickstack/observability/overview), its [MCP server](https://clickhouse.com/docs/clickstack/observability/mcp) and [alerts](https://clickhouse.com/docs/clickstack/features/alerts); its [API key announcement](https://clickhouse.com/blog/building-headless-ai-sre-agents-with-clickstack-mcp-api-keys); [auth.md](https://clickhouse.com/auth.md); ClickStack's [webhook template variables](https://github.com/ClickHouse/ClickStack/blob/main/docs/alert-webhook-template-variables.md); and the server's OAuth metadata and its answers to a made-up key.
