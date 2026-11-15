# Bree: Architecture

This document describes the system as we intend to build it. Where we keep
things simple now and plan to make them more complex later, it says so, along
with what we do today to keep that later step cheap.
[vision.md](vision.md) describes the *why*.

## Architectural rules

These rules hold everywhere. Changing one takes an explicit decision recorded
in [decisions/](decisions/).

1. **No agent in the core.** The core contains no LLM loop or model calls. It
   is deterministic code: ingress, identity, intent, routing, policy,
   approvals, credentials, audit and orchestration. Every agent runs on the
   substrate, behind ACP. This leaves room to add our own ACP agent beside
   Claude Code and Codex without touching the core.
2. **Credentials never enter the sandbox.** The core holds every secret. Every
   effect an agent has on the world goes through a gateway that the core
   controls: MCP tools, or egress through a proxy that injects credentials.
3. **Rules live in code at boundaries the agent can't bypass.** These are the
   gateway, the egress proxy and the sandbox. Prompts and harness hooks can
   guide the model, but they never enforce a rule.
4. **Fail closed.** An unknown principal, a missing policy, an approval that
   times out or an unreachable policy service all mean *deny*, and the denial
   is visible to the humans involved.
5. **Harness parity.** Claude Code and Codex are equals. Differences between
   them are handled in the runner, never in the core. A conformance suite runs
   the same scenarios against both.
6. **Agent-first platform.** Every operation is a domain function exposed
   through the HTTP API and MCP. The web UI calls the same functions. No
   feature exists only in the UI.
7. **Everything is scoped to an organization.** Every tenant-owned row carries
   an `org_id`, and domain code never queries across organizations. This keeps
   the move to cells (see [Scaling](#scaling)) mechanical.

## System overview

```
 Slack ─┐                                         ┌──────── Agent Substrate (k8s) ────────┐
 GitHub ┼─▶ Ingress ─▶ Core (Phoenix) ◀── ws ─────┼── Runner ─ACP─▶ Harness (Claude Code │
 Linear ┘              │  identity, intent,       │   (per session)        or Codex)     │
                       │  routing, sessions,      │                 │                    │
 API ──────────────────┤  policy, approvals,      │                 │ MCP / HTTPS        │
 MCP ──────────────────┤  audit                   └─────────────────┼────────────────────┘
 Web (LiveView) ───────┘  │                                         ▼
                          ├────────────── Tool gateway (MCP) ◀──────┤
                          │                                         ▼
                          └────────────── Egress gateway ◀── all other network traffic
                                              │  (default deny, credential injection)
                                              ▼
                                  GitHub, model APIs, package registries, ...
```

## Components

### Core (`bree-core`, Elixir/Phoenix)

The control plane. It is deterministic, contains no agent, and is the only
component that holds credentials.

- **Ingress adapters**, one per surface (Slack, GitHub, Linear). Each verifies
  webhook signatures, resolves the organization and the acting principal,
  normalizes the event into an internal `Message`, and acknowledges within
  milliseconds (for example with a 👀 reaction) so humans never wait in
  silence.
- **Conversations and routing.** A conversation is a thread on a surface. The
  router decides, in code, whether a message starts a session, continues one,
  answers an approval or should be ignored.
- **Turn coordinator.** Each session processes one turn at a time. It decides,
  in code, what happens to messages that arrive while a turn is running: queue
  them, steer the current turn if the harness supports it, or cancel on an
  explicit stop. This is the core of the multiplayer behavior and it is not
  left to the model.
- **Session orchestrator.** Creates, resumes, suspends and destroys agent
  sessions on the substrate. It is the only code that talks to the substrate's
  API.
- **Tool gateway.** An MCP server that agents call for structured actions such
  as posting to Slack, updating Linear or commenting on a PR. Every call is
  checked against policy, run as the turn's principal with credentials that
  the core injects, and audited.
- **Policy and approvals.** These evaluate each action against the
  organization's policy and the current intent. The outcome is `allow`,
  `require approval` or `deny`. An approval is requested from the right human
  on the surface where the work is happening, or through the API. When it
  times out, the action is denied.
- **Audit log.** An append-only record of every message, turn, tool call,
  egress decision, approval and configuration change, attributed to a
  principal.
- **Platform API, MCP and web UI.** These expose the same domain layer. See
  [Agent-first platform](#agent-first-platform).

### Agent Substrate (Kubernetes)

Agent sessions run on [Agent Substrate](https://opensource.googleblog.com/2026/11/sandboxing-untrusted-ai-agents-at-scale.html).
It multiplexes many sessions over a pool of warm worker pods, isolated with
gVisor. Idle sessions are checkpointed to storage with their full memory and
file-system state, and they resume onto any free worker.

What this means for the design:

- **Sessions are cheap to keep.** By default, one session per conversation
  persists for the conversation's lifetime. A session is suspended between
  turns and resumed when the next message arrives, with the prompt cache and
  working state intact.
- **A resumed session may land on a different worker and loses its network
  connections.** The runner treats reconnecting to the core as a normal part
  of every resume. No design may assume that a session stays on one node or
  keeps a socket open.
- **No application environment by default.** A session starts with a shell, a
  file system and the harness. The agent asks for an application environment
  (databases, services, a running app) only when the work needs one, and that
  request goes through policy like any other.

### Runner (`bree-runner`)

A small process inside each session. It:

- connects outbound to the core over a WebSocket, authenticated with a token
  scoped to the session (the sandbox accepts no inbound connections);
- starts the chosen harness through its ACP adapter and relays turns, streamed
  output, cancellations and permission requests between the core and the
  harness;
- configures the harness's MCP connection to the tool gateway and points its
  network traffic at the egress gateway.

Language: to be decided, after the latency spike. The ACP adapters for both
harnesses shape that choice.

### Harnesses

Claude Code and Codex run behind ACP adapters. A future harness of our own is
just another ACP agent, and it uses the same runner and the same MCP tools.
Harness hooks can add guidance, but enforcement belongs to the gateways.

### Gateways: how Bree touches the world

The sandbox has two ways out, and both are controlled by the core:

1. **The tool gateway (MCP).** This is the preferred path because it is
   structured, which allows fine-grained policy. When a capability can be a
   tool, it should be one.
2. **The egress gateway.** All other network traffic from the sandbox,
   including `git` over HTTPS, package registries and model APIs, goes through
   a proxy. The proxy denies everything by default, allows specific hosts per
   policy, and injects credentials for the turn's principal into requests to
   allowed hosts. The sandbox trusts the proxy's CA, so it can see the request
   and attach auth. The agent never sees a token.

Model API traffic follows the same path. The harness is configured with a
placeholder credential, and the egress gateway injects the real one: the
organization's API key, or the subscription token of the member who asked.
This means that switching to another member's model account between turns
doesn't require restarting the session.

Implementation of the egress gateway: undecided. We'd rather adopt an existing
proxy, with policy and credential decisions delegated to the core, than build
one.

## Identity and multiplayer

### Principals

- **Organization**: the tenant. It owns Bree's configuration, policy, memory
  and audit log.
- **Member**: a human in an organization. A member is linked to their external
  identities (Slack user, GitHub user, Linear user) and to their OAuth grants,
  which the core holds.
- **Bree**: the organization's own agent identity on each surface: a Slack app,
  a GitHub App installation, a Linear agent. She uses it for autonomous work,
  and wherever a surface requires a bot actor.
- **Platform agent**: an external agent that uses Bree's API or MCP on behalf
  of a member, with an API credential scoped to that member.

A human can belong to several organizations, so the human's identity is global
and memberships are per organization. That global identity is one of the few
tables that isn't scoped to an organization.

### Turns carry the principal

Each turn has exactly one **principal**: the member whose message started it,
or Bree for autonomous work. Tool calls and egress during the turn act as that
principal. What the agent may do is the intersection of:

- what the principal may do on the target system,
- what the organization's policy allows Bree to do for that principal, and
- what the current intent covers.

### Information flow (a hard multiplayer problem)

A session's **audience** is everyone who can see its conversation, for example
the members of the channel. Anything Bree reads during a session can end up in
front of that audience, and a later turn by a different person can ask about
it. So:

- Resources carry a visibility label where the source system provides one: a
  private repo, a restricted Linear team, a DM.
- When a read would bring data into a session whose audience is wider than the
  resource's visibility, the read needs the principal's explicit approval
  ("this will expose `acme/payroll` to #eng"). When in doubt, it is denied.
- A DM with Bree is a session whose audience is one person.

The details are still open. The rule that we fail closed is not.

## Intent

An **intent** is a recorded object. It holds who defined it, what is asked,
its constraints and scope (which repos, issues and environments), its
acceptance criteria and its autonomy level. It can be:

- **one-off**: created implicitly from a request ("fix the flaky test in
  `billing`"), and
- **standing**: work Bree does on her own over time ("keep dependencies
  current in these repos, open PRs, never merge").

Sessions run under an intent. The intent's scope narrows the policy in code.
A session working on `acme/web` can't push to `acme/infra`, whatever the
model decides. When the model wants to go beyond the intent, it asks, and a
human widens the intent or says no.

## Agent-first platform

- The domain layer is Phoenix contexts, with operations shared by the HTTP API
  (JSON, with an OpenAPI spec), the platform MCP server and the LiveView UI.
- **Registration and setup are agent-first.** An agent can create an
  organization and obtain a scoped credential through the API. A human claims
  ownership by verifying an email address before anything privileged happens.
  Connecting Slack, GitHub or Linear needs a human's consent anyway, because
  those are OAuth installs, and the platform hands the agent the URL to give
  the human.
- Bree can configure Bree through the same platform MCP, under the same policy
  as any other tool. This is how self-improvement turns into actual changes.

## Configuration: what the team builds together

An organization's Bree is made up of skills, instructions, MCP tool
connections, policies, and standing intents. Configuration is versioned and
every change is audited, so the team can see who taught Bree what and roll it
back.

Open question: should a git repository that the organization owns be the
source of truth for configuration, so that changes are reviewed as PRs
(including ones Bree proposes), or should the core be the source of truth,
with optional git sync?

## Self-improvement

1. **Traces.** Every session records turns, tool calls, approvals and denials,
   and outcomes: was the PR merged or reverted, how did people react, were
   there corrections.
2. **Evals.** Scenario suites, built from real traces with the organization's
   consent and from our own, run against both harnesses.
3. **Improvement loop.** Proposed changes to skills, instructions or policy
   are evaluated before they apply. Depending on the organization's policy,
   they either wait for a human's approval or are applied automatically when
   the evals pass.

This comes after the first slice. Traces and the audit log are built in from
the start so that the data exists when we need it.

## Data

- **PostgreSQL** is the system of record, and Oban runs background work on it.
- **Object storage** holds large artifacts: full transcripts, logs and session
  attachments.
- **IDs** are UUIDv7, globally unique, so data can move between cells without
  rewriting IDs.
- **Secrets** use envelope encryption with a data key per organization,
  wrapped by a KMS.

## Scaling

We add scaling complexity in stages. Each stage lists what we build at that
point and what we already do earlier so that the step stays cheap.

| Stage | Shape | Keeps the next stage cheap |
|---|---|---|
| **1. Now** | One region. A clustered Phoenix deployment, one Postgres, Oban, one substrate cluster. | `org_id` on everything, no cross-org queries, UUIDv7, the orchestrator behind an interface, audit as an append-only event stream |
| **2. Growth** | Read replicas; audit and trace tables partitioned by time; ingress and gateway as separate deployments; several substrate clusters | Gateways are stateless and their policy decisions are cacheable; ingress resolves the organization early |
| **3. Cells** | Organizations pinned to cells, each with its own Postgres, core and substrate; a thin global layer for routing, identity and billing; regional cells for data residency | The global identity table stays small; nothing in a cell depends on another cell |

We don't build stage 2 or 3 until there's a measured reason to. We also don't
break the rules that keep them possible.

## Repositories

Bree is several repositories, brought together by a **home repo** (this one).
See [decision 0004](decisions/0004-home-repo.md).

| Repo | Local path | What |
|---|---|---|
| `benjaminwood/bree` | `.` | Home: docs, decisions, the manifest, cross-repo tooling |
| `benjaminwood/bree-core` | `core/` | Control plane (Elixir/Phoenix), including the MCP tool gateway and the platform API, MCP and web UI |
| `benjaminwood/bree-runner` | `runner/` | In-sandbox bridge. Owns the core–runner protocol |
| `benjaminwood/bree-substrate` | `substrate/` | Agent Substrate on Kubernetes, worker pools, sandbox network policy, and the sandbox images |
| `benjaminwood/bree-egress` | `egress/` | Egress gateway |

Planned, created when their first code lands:

| Repo | What |
|---|---|
| `bree-infra` | Cloud foundations: accounts, clusters, Postgres, KMS, object storage, DNS, environments. Has tighter access than the rest |
| `bree-evals` | Scenario suites, session replays and the harness conformance suite |
| `bree-cli` | Agent-first CLI for registration, setup and configuration, plus SDKs generated from the OpenAPI spec |
| `bree-skills` | First-party skills and playbooks shipped to organizations |
| `bree-site` | bree.bot website and public docs |

`config/repos.yml` is the manifest, and `bin/bootstrap` clones what it lists.
See [decision 0005](decisions/0005-repository-boundaries.md) for where the boundaries are and why.

The protocol between the core and the runner crosses a repository boundary, so
it is **explicitly versioned**. The runner announces its protocol version when
it connects. The core accepts a declared range of versions and refuses
anything outside it. This also matters in production, where suspended sessions
can resume on runner images older than the core.

## Open questions

- **Subscription tokens.** Do Anthropic's and OpenAI's terms allow a commercial
  multi-tenant product to use members' Claude and ChatGPT subscription
  credentials? This needs confirming early, with the vendors directly if
  necessary.
- **Latency.** How long does a warm-resumed Claude Code or Codex session take
  to deliver its first token and its answer on a trivial chat turn? This
  decides how much more we invest in the harness-only path.
- **Egress gateway technology**, and whether both harnesses work when the
  credential is injected through a proxy.
- **Runner language.**
- **Source of truth for configuration**: git or the core.
- **Information-flow labels**: what each surface exposes, and the approval
  experience.
