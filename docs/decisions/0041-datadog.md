# 0041: Datadog

**Status:** Proposed, 2026-12-22. Not built: waiting for a sandbox organization to verify the points marked below. Amends 0030 (connectors verified by a token). Builds on 0012 (secrets), 0015 (observability), 0018 (MCP and tool policy), 0030 (extensions) and 0035 (approvals). 0042 (ClickHouse Observability) follows the same shape.

## Context
- Teams keep their production logs, traces, metrics and monitors in Datadog. An agent fixing a bug needs to read them, and a monitor that fires is a good reason to start an investigation (golden workflow 3).
- **Nobody talks to Bree through Datadog.** By 0030's test it isn't a provider. It's a source of tools and a source of events.
- **Datadog runs a remote MCP server,** one endpoint per site (`https://mcp.datadoghq.com/v1/mcp` for US1). It isn't available on the GovCloud sites.
  - **As a person:** OAuth 2.1 with PKCE (S256) and dynamic client registration, which 0018 implements. An organization may have to allow Bree's redirect URL first.
  - **As a service account:** a Service Access Token (SAT) in `Authorization: Bearer`. Its scopes are mandatory and its expiry is optional. Datadog advises against API and application keys here.
  - Datadog checks the caller's own permissions on every call. Writing also needs `mcp_write`, and an admin can turn writes off for the whole organization.
  - `toolsets` and `omit_tools` in the URL choose the tools. With neither, only `core` is served.
- **`core` includes `execute_code_write`:** one tool that runs an agent's JavaScript to create, change or delete resources. `execute_code` does the same for reads. A policy that names tools can't see what a script does.
- Limits: 50 calls in 10 seconds, which Datadog calls fair use and may change.
- **Monitor webhooks aren't signed.** A webhook has a URL, a payload template, custom headers and optionally OAuth client credentials. It's retried up to 5 times, on a 5xx or a missed connection, with a 15-second timeout.
- **Bree's connectors verify HMAC signatures only** (0030), so they can't take a Datadog webhook today.
- Results carry text that outsiders can write: log lines, user agents, tags, SQL.

## Decision
**No Datadog code in the core. Agents read Datadog through its MCP server, registered twice: once as people, once as a read-only service account for work nobody asked for. Alerts arrive through an extension's connector, which learns to verify a token.**

### Two registrations
| | `datadog` | `datadog-service` |
|---|---|---|
| Authenticates as | Each person (`person`) | A service account's SAT (`secret`) |
| Offered to | Front and task agents | Run and task agents |
| For | Work a person asked for | Work an extension started |
| Can write | What the person can, after an ask | Nothing: the SAT has read scopes only |

- **Why two:** a server that acts as each person refuses an agent working for nobody (0018), and an investigation an alert started is exactly that. A single service account would show everyone whatever it can see, whatever their own role in Datadog.
- **A tool-policy rule keeps them apart:** `datadog-service__*` is allowed when an extension started the work, and denied otherwise. Without it, a person's task agent could read through the service account what the person can't.
- **There is no fallback** from one to the other. An agent whose person hasn't linked Datadog is told so.

### Which tools
- **Both URLs name their toolsets:** `?toolsets=core,apm,alerting&omit_tools=execute_code_write`. An owner adds others as teams need them. Never `all`, and never `remote-actions`, which runs commands on hosts.
- **`execute_code_write` is always omitted.** Its approval would show a script, not a change. Narrow write tools do the same work and can be asked about one at a time.
- **`execute_code` stays.** It only reads, within the caller's permissions, and one script replaces many calls. 0018 audits its arguments.
- **Reads run and writes ask.** The server's switch is `listed`: the read tools are allowed by name, and writes such as `create_datadog_monitor` and the notebook tools are `ask`. A tool Datadog adds later isn't offered until an owner lists it.

### Alerts
- **An extension declares a `datadog` connector,** and an owner puts its URL in Datadog's Webhooks integration. A monitor notifies it with `@webhook-<name>`.
- **Connectors gain a second way to verify: a token** (amends 0030). `verify: {"scheme": "token", "header": "x-bree-token"}` compares that header with the organization secret the connector names, in constant time. `hmac` stays the default. Everything else stays: refusal before the body is read, the flood limit, the size cap and dedupe.
- **A token is weaker than a signature.** It doesn't cover the body, and whoever sees one request can send another. So:
  - a source that can sign must use `hmac`, and the owner's approval says which one a connector uses;
  - the token is only ever a header, never part of the URL, which proxies log;
  - **the event is a signal, not a fact.** The extension reads the monitor's current state through Datadog's API before it acts.
- **The payload is a template the extension ships,** with `$ID` (dedupe), `$ALERT_CYCLE_KEY`, `$ALERT_ID`, `$ALERT_TRANSITION`, `$ALERT_SCOPE`, `$ALERT_TITLE` and `$LINK`.
- **One workflow instance per alert cycle:** the key is `$ALERT_CYCLE_KEY`, so a re-trigger or a recovery reaches the investigation already open.
- **The starter subscription opts in to events no member caused** (0030). An alert has no person behind it.

### What an investigation may do
- The reference extension posts in Slack, then calls `agents.run` with `datadog-service` tools and a read-only checkout. The agent reports a likely cause, with evidence as links to Datadog.
- **It changes nothing by itself.** Fixing the bug is a task a person starts with a button, and that click names who the task works for.
- **Alert storms** are bounded by the extension's budget and rate limit (0030), and the extension groups monitors by service before it starts an agent.

### Why not
- **A provider in the core,** like Linear (0037) or Jira (0038). There's no conversation in Datadog to hold, so no identity, mention or reply for the core to own.
- **Our own Datadog tools** over its REST API. Datadog maintains its server, and it already enforces each person's permissions.
- **Only a service account.** Simpler, but everyone in Bree would see what it sees.
- **A Datadog key as a secret with an egress grant** (0025). It works, but calls skip the tool policy and its asks.

## Consequences
- A team connects Datadog with two `bree mcp add` commands and a few policy rules. The one core change is the connector's token check, which serves any system that can't sign.
- Production logs reach the model provider, and may hold personal data. What leaves is limited in Datadog, by role, data access controls and log restriction queries. Bree's setup page says so before the commands.
- An owner has to rotate the SAT. We recommend a one-year expiry.
- Each person links Datadog once.
- **Not decided here:** sending Bree's own logs to Datadog. 0029 already lets an install feed its own stack over OpenTelemetry.

## Build plan
1. **Connector tokens:** `verify.scheme` in the manifest, `Bree.Extensions.Connectors` and the SDK, the approval's wording, and [extension-protocol.md](../extension-protocol.md). Tests: a wrong, missing or empty token is refused, and an existing manifest still means `hmac`.
2. **Site page:** both registrations, the policy rules, the SAT's scopes, and what to restrict in Datadog first.
3. **Reference extension:** the connector, the payload template, the investigation, and golden workflow 3 run against a fake Datadog.

## To verify in a sandbox
1. Linking a person end to end: whether dynamic registration accepts Bree's redirect URL as it is, or an admin must allow it first.
2. That the server keeps `omit_tools` in force on calls as well as listings.
3. The smallest set of SAT scopes that serves the read tools, and that a write with it is refused.
4. That `$ALERT_CYCLE_KEY` is the same on trigger, re-trigger and recovery, and whether a multi-alert monitor has one per group.
5. That `$ID` is unchanged across retries.
6. Whether an hour's investigation stays within the rate limit.

## Sources
Read 2026-12-22: Datadog's docs on the [MCP server](https://docs.datadoghq.com/mcp_server/), its [setup](https://docs.datadoghq.com/mcp_server/setup/), [tools](https://docs.datadoghq.com/mcp_server/tools/) and [access control](https://docs.datadoghq.com/account_management/rbac/mcp_access/), [Service Access Tokens](https://docs.datadoghq.com/account_management/service-access-tokens/) and [webhooks](https://docs.datadoghq.com/integrations/webhooks/); and the US1 server's OAuth metadata.
