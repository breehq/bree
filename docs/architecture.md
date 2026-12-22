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
6. **Agent-first platform, CLI first.** Every operation is a domain function
   exposed through the HTTP API and MCP. The CLI is the first human interface:
   anything a web UI could do, the CLI does first
   ([ADR 0010](decisions/0010-cli-first.md)). A web UI calls the same
   functions and never leads.
7. **Everything is scoped to an organization.** Every tenant-owned row carries
   an `org_id`, and domain code never queries across organizations. Postgres
   enforces it with composite foreign keys and forced row-level security
   ([ADR 0009](decisions/0009-organizations-are-tenants.md)). This keeps the
   move to cells (see [Scaling](#scaling)) mechanical.
8. **Observable by agents.** The software factory that builds Bree is
   agent-first too. Anything important is a structured log line with its
   correlation keys, and every log is queryable in the cluster by people and
   agents alike ([ADR 0015](decisions/0015-observability.md)).

## System overview

```
 Slack ─┐                                    ┌──────────── Agent Substrate (k8s) ─────────────┐
 GitHub ┼─▶ Ingress ─▶ Core (Phoenix) ──HTTP/WS─┼─▶ router ─▶ Sandbox: Runner ─ACP─▶ Harness     │
 Linear ┘              │ identity, intent,      │   (wakes a      (one per          (Claude Code │
                       │ routing, sessions,     │    suspended    session)           or Codex)   │
 CLI ─▶ API ───────────┤ policy, approvals,     │    sandbox)                        │           │
 MCP ──────────────────┤ audit                  │                                    │ all TCP   │
 Web UI (later) ───────┘  │  ▲   ▲              │                                    ▼           │
                          │  │   └── MCP ───────┼── tool calls ── Substrate egress gateway       │
                          │  │                  │                 (default deny, TLS intercept)  │
                          │  └── FetchSecret ───┼── bree-egress ◀─┘ credential provider          │
                          │                     └────────────────────────│───────────────────────┘
                          ├── ateapi (gRPC): create / resume / suspend / tag
                          │                                              ▼
                          │                          GitHub, model APIs, package registries, ...
                          └── bree-builder ─▶ executor pods ─▶ registry ─▶ workspace images
                              (sources by content)               (pulled by Substrate's workers)
```

The core reaches each session **inbound**, through Substrate's router. A
session's only way out is Substrate's egress gateway. That covers the MCP
calls back to the core's tool gateway, and everything else.

## Components

### Core (`bree-core`, Elixir/Phoenix)

The control plane. It is deterministic, contains no agent, and is the only
component that holds credentials.

- **Ingress adapters**, one per surface (Slack, GitHub, Linear). Each verifies
  webhook signatures, resolves the organization and the acting principal,
  normalizes the event into an internal `Message`, and acknowledges within
  milliseconds (for example with a thread status) so humans never wait in
  silence.
  Slack's is built ([ADR 0024](decisions/0024-slack.md)): one app per
  install, a workspace per organization, and a thread as a conversation.
  GitHub's is built too ([ADR 0036](decisions/0036-github-conversations.md)):
  a mention of Bree's app in an issue or pull request, by someone with write
  access whose account is linked, makes that issue or pull request a
  conversation. Anyone else gets no reply.
  A **connected app** ([ADR 0039](decisions/0039-connected-apps.md), proposed)
  is a surface a company builds into its own product: its backend signs an
  assertion for the person on a page, and exchanges it for a token that opens
  one conversation for at most 15 minutes.
- **Conversations and routing.** A conversation is a thread on a surface. The
  router decides, in code, whether a message starts a session, continues one,
  answers an approval or should be ignored.
- **Agent coordinator.** One per agent session. It sends each message to the
  harness as it arrives, even while the agent works: the agent takes it into
  the work in progress or holds it for the next round (ACP v2). It tracks
  **runs**, the agent's work from leaving idle until idle again, attributes
  each message to its sender, and tells everyone waiting when a run ends
  ([ADR 0020](decisions/0020-acp-bridge-runs-direct-tasks.md)). This is the
  core of the multiplayer behavior and it is not left to the model.
- **Session orchestrator.** Creates, resumes, suspends and destroys agent
  sessions on the substrate. It is the only code that talks to the substrate's
  API.
- **Tool gateway.** An MCP server that agents call for structured actions such
  as posting to Slack, updating Linear or commenting on a PR. Every call is
  checked against policy, run as the person the agent acts for with
  credentials that the core injects, and audited.
- **Policy and approvals.** These evaluate each action against the
  organization's policy and the current intent. The outcome is `allow`,
  `require approval` or `deny`. An approval is requested from the right human
  on the surface where the work is happening, or through the API. When it
  times out, the action is denied.
- **Audit log.** An append-only record of every message, run, tool call,
  egress decision, approval and configuration change, attributed to a
  principal.
- **Platform API, MCP and web UI.** These expose the same domain layer. See
  [Agent-first platform](#agent-first-platform).

### Agent Substrate (Kubernetes)

Agent sessions run on [Agent Substrate](https://github.com/agent-substrate/substrate)
(pinned to v1.0.0). Details on how we integrate, checked against its source, are in
[reference/substrate.md](reference/substrate.md). It multiplexes many sandboxes (Substrate calls them *actors*) over a
pool of warm worker pods. Sandboxes are isolated with gVisor by default, or in
microVMs where KVM is available. A suspended sandbox is checkpointed to object
storage and resumes onto any free worker.

**Agents ([ADR 0008](decisions/0008-front-agents-and-task-agents.md)):** a
**front agent** talks to the people in a conversation and delegates through the
core. What one is for comes from its **profile**: instructions, procedures and
the tools it's narrowed to, published as versions that don't change. A profile
grants nothing, and one that doesn't delegate gets no task or repository tools
([ADR 0040](decisions/0040-agent-profiles.md), proposed). A **task agent** does
one task in its **workspace**: the sandbox holding the
repository and the application environment. Every task works in one of the
organization's repositories, from a branch or pull request, and continuing work
goes to the task that already has its context
([ADR 0019](decisions/0019-tasks-repositories-environments.md)). Its workspace
is an instance of an **environment** the repository defines in
`.bree/environments/`: a graph of cached build steps, any of which can run
services beside it and keep their data, then a warm stage that starts the
services, snapshotted so workspaces fork with them running
([ADRs 0016](decisions/0016-environment-builds.md) and
[0023](decisions/0023-build-executor.md),
[the format](reference/environment-definitions.md)). A task builds its
environment at its commit, starting from the newest ready build of the same
digest (what the build keys on), so code-only commits don't wait; its
checkout brings the snapshot's files up to its commit. A push to a branch
builds what it changed, and a push to the default branch also refreshes the
snapshot in the background when the files its warm stage holds changed
([ADR 0026](decisions/0026-current-snapshots.md)). A repository without
definitions gets a generic environment.

A task agent can change its own environment
([ADR 0022](decisions/0022-agents-change-their-environment.md)): it validates
and builds definitions from its workspace as they are, tries commands in a
throwaway sandbox of a build, and moves into a new sandbox of a build. A move
carries its session (each harness's files, resumed with ACP's
`session/resume`), its repository and working tree, and the paths it names.
The new sandbox fetches history from origin; only the agent's own work streams
from the old runner to the new one, through the core.
The core decides nothing about when to move: the agent does.

**Mapping:** each agent session is one **sandbox**. Its image and resource class
come from an **ActorTemplate**, which `bree-substrate` defines. An
**atespace** is Substrate's tenancy and policy boundary, and the plan is one
per organization. Whether that holds at large numbers of organizations is an
open question. The core is the only client of Substrate's control plane: its
session orchestrator calls `ateapi` over gRPC to create, resume, suspend and
delete sandboxes.

What the platform gives us, and what it means for the design:

- **Suspension is explicit.** Nothing suspends on idle. The agent coordinator
  suspends a session once it has nothing in flight. A conversation's front
  agent is light, so it suspends as each turn ends and frees its worker; a
  suspend and a resume each take under a second. A task's agent waits 30
  seconds first, so quick follow-ups find it warm.
- **Tasks expire, and their sandboxes go with them.** A task ends by itself a
  day after its pull request is merged or closed, or after 14 days without
  activity; both periods are organization settings. It never expires while
  it works. The core then deletes its sandbox and snapshots, and keeps its
  record and history, so it can be read but not continued: a message to it
  is answered with how to start a new task on its branch. Cancelled tasks'
  sandboxes are deleted too. A sweep job finds what's due, and each deletion
  holds the agent's claim, so it happens once across nodes
  ([ADR 0032](decisions/0032-task-expiry.md)).
- **A request resumes a suspended sandbox.** Traffic sent through Substrate's
  router wakes a suspended sandbox and is delivered once it is running. So the
  core doesn't need to resume a session before sending it a message.
- **Resume fidelity.** By default a snapshot includes memory: the process
  tree, RAM and the file system. A resume can land on a different worker. A
  memory restore needs a worker with a compatible runtime and CPU, otherwise
  it falls back to a file-system-only cold boot. Sessions must survive that:
  the harness's conversation state has to be on disk, not only in memory.
  Google gives the resume time as under 500ms. We measure it ourselves (see
  the first goal).
- **Snapshots can be lost.** An asynchronous suspend uploads in the
  background, so if a node dies before the upload finishes, that state is
  gone. The core keeps the transcript of record, which means a lost snapshot
  costs warm state, not the conversation.
- **Snapshots hold everything in memory**, including the conversation, and
  Substrate doesn't encrypt them per sandbox. An editor of an atespace can
  clone any sandbox in it. So nothing secret lives in a sandbox (ADR 0003), and
  atespace access belongs to the core alone.
- **Workers are privileged** (root, `SYS_ADMIN`, `NET_ADMIN`) and need trusted
  nodes. Isolation comes from the sandbox (gVisor or a microVM) inside the
  worker. Substrate nodes run nothing else.
- **Networking.** All TCP leaving a sandbox is redirected to the egress
  gateway. Other protocols are dropped, and DNS only resolves names that the
  policy allows. Outbound WebSocket and raw TCP are blocked.
- **Application environments live in workspaces.** A front agent's sandbox has
  no application environment. A task agent's workspace starts with a shell, the
  repository and the harness. It starts databases, services or the app only
  when the work needs them, and that request goes through policy like any
  other.

### Runner (`bree-runner`)

A small server inside each sandbox, and the sandbox's entry point. It:

- **listens** for the core's HTTP and WebSocket requests, which arrive
  through Substrate's router. The runner never dials the core: the egress
  gateway blocks outbound WebSocket, and inbound traffic is what wakes a
  suspended sandbox. The router only admits callers it has been told to trust,
  and the runner also checks a session token that the core presents;
- bridges ACP v2 between the core and the harness: it starts the chosen
  harness through its ACP adapter and owns the ACP session's lifecycle,
  forwards any JSON-RPC message the core sends, and logs everything on the
  wire for the core to read. A new ACP feature needs no change to the runner
  ([ADR 0020](decisions/0020-acp-bridge-runs-direct-tasks.md));
- configures the harness: its MCP connection to the core's tool gateway, a
  placeholder model credential, and trust for the egress gateway's CA;
- answers Substrate's wake probe, and after every resume re-checks the
  harness process (restarting it from on-disk state after a cold boot);
- declares the version of the core–runner protocol it speaks, so the core
  can refuse versions outside its supported range;
- ignores SIGTERM on worker eviction, so that the core can suspend it
  cleanly.

**The protocol assumes connections break.** The router caps how long a
stream can last, and a suspend breaks open connections. So a message is
*submitted* with one request, and every answer, update and request from the
harness goes to an **append-only log** inside the runner, which the core
*reads* with a cursor and resumes after any disconnect. No state lives only in a connection. The runner listens on
port 80 and serves a wakeup probe, which is also its only signal that it was
woken.

Language: TypeScript on Node 22 for now; see [decision 0007](decisions/0007-runner-in-typescript.md).

### Builder (`bree-builder`)

Builds environments from `.bree/environments/*.yml` definitions
([ADRs 0016](decisions/0016-environment-builds.md) and
[0023](decisions/0023-build-executor.md)). Only the core calls it,
with its service-account token. It fetches a repository's commit, or takes an archive of a
task's workspace, into a per-organization source store, by content, and
reports which environments the source defines and each one's digest.

To build, it walks the step graph. Each step's key is computed once its
parents finish (keys follow content), looked up in the organization's
repository of the in-cluster registry, where step results are manifests
tagged by key, and a miss is sent to an executor. **Executors** are pods the
builder creates through the Kubernetes API, leased to one organization and
deleted once idle, so an organization that isn't building costs nothing; an
owner can keep its executors warm longer (`bree environments settings`). An
executor's extracted layers live on a PersistentVolumeClaim that outlives
it, so the next executor of that organization and size starts warm on the
same node. The install's operator sets quotas per organization: executors
at once and registry storage. The builder alone holds the install's registry
identity, and gives each executor a registry credential before the executor
takes work, renewing it before it expires. With Amazon ECR the credential
reaches only the organization's repositories; with a Docker login it is the
install's own login. An
executor (`bree-executor`) runs each step as a runc container on an overlay
of its layers, with its own network namespace, its services beside it, and a
local cache of extracted layers; it captures what the step changed, and each
service's data, as layers. Executors run as privileged pods today, on the nodes the operator places
them on; the design allows a VM per organization later. The builder then assembles the
environment's image, and each data-keeping service's image, from layers
already in the registry, and reports the environment's runtime. Image
services' images are copied into the registry
([ADR 0021](decisions/0021-image-services.md)).
The core then makes the image a template, with a container beside the
workspace for each image service, runs the warm stage in a sandbox (services
started and ready, warm script run), and suspends and tags it. Workspaces
fork from that tag, so they start with their services running and their data
seeded. Before any of it, the core checks that the image has `git` on its
`PATH` outside the agent layer, which ships none: tasks check out their
repository with it. A build with no warm stage boots one sandbox for the
check and deletes it.

**Secrets in builds** ([ADR 0025](decisions/0025-build-secrets.md)). An
organization's secrets carry grants: added at egress for named hosts, for
build steps, agents or both; mounted in steps that list them; or used to pull
images. Model credentials are secrets named after their provider. Agents get
granted credentials the way they get the model's: a rule in their egress
policy, which `bree-egress` resolves only while the grant allows it. With each build's request,
the core sends what its grants allow, and the builder holds that in memory for
the build alone. The executor's egress proxy adds credentials to steps' HTTPS
requests, behind a CA of the step's own, so steps never hold them. Only
default-branch builds that no task started receive mounted secrets, unless an
owner approves a build. A step's key covers a secret's version, never its
value, and a step that leaves a mounted value in its output or log fails.

### Harnesses

Claude Code and Codex run behind ACP adapters. A future harness of our own is
just another ACP agent, and it uses the same runner and the same MCP tools.
Harness hooks can add guidance, but enforcement belongs to the gateways.

### Gateways: how Bree touches the world

Every byte leaving a session goes through **Substrate's egress gateway**
(Envoy or agentgateway), configured by a per-sandbox `EgressPolicy`. The policy
denies everything by default. Hosts are allowed by name. For HTTPS hosts
that need credentials, the gateway terminates TLS (the sandbox trusts the
gateway's CA) and **replaces a placeholder header** with the real credential.

Destinations:

1. **The core's tool gateway (MCP).** This is the preferred path because it
   is structured, which allows fine-grained policy. When a capability can be
   a tool, it should be one. The gateway authenticates the caller with an
   **actor JWT**, a token that Substrate mints for the specific sandbox and the
   egress gateway injects. So the core knows which session is calling, and
   the sandbox holds no secret. It serves Bree's own tools, extensions' tools,
   and the tools of MCP servers the organization registered, through a proxy
   that adds each server's credential (an organization secret, the OAuth
   authorization of the person the agent acts for, or what a connected app
   delegated for them) and marks every result as untrusted data. All of them
   pass one policy and one audit ([ADR 0018](decisions/0018-mcp.md)).
2. **Git:** through Bree's git gateway, `bree-gitgw` ([ADR 0017](decisions/0017-git-providers.md)).
   A workspace's `origin` is the gateway, which asks the core per request and
   pushes as the person the agent acts for, at the branches the repository allows.
3. **Everything else:** model APIs, package registries, other APIs. These go
   to hosts the agent's policy allows, with credentials injected where a
   secret is granted for the host.

**`bree-egress` is Substrate's credential provider.** When a rule needs a
credential, Substrate's gateway calls a credential provider over mTLS
(`CredentialProvider.FetchSecret`), passing the identity of the sandbox it
verified. `bree-egress` serves the `ate-secret://bree.bot/...` URIs. It maps
the sandbox to its session and the person it acts for, asks the
core for that principal's credential for the target, and fails closed on any
doubt. The credential URI in a policy names a *role* (for example
`ate-secret://bree.bot/github/acting-principal`), not a stored secret. That is
how the identity in use follows the work without changing the policy.

The **core writes each sandbox's `EgressPolicy`** from the organization's policy
and the session's intent. Allowlists live in the core, and Substrate enforces
them ([ADR 0033](decisions/0033-network-access.md)). An agent's policy is
composed from five sources, in order of precedence:

1. Bree's own destinations: the model API, the tool gateway, the git gateway;
2. secrets granted to agents, at their hosts, with their credentials;
3. the organization's **baseline rules** for the agent's kind and repository,
   which can name **presets** Bree maintains (`package-registries` is on for
   task and run agents in every organization);
4. its environment's **requests** (the definition's `network` section), each
   within the organization's **ceiling**, which is empty by default;
5. access a person **approved** for its task, when an owner lets agents ask
   (`request_network_access`, decided in Slack or with `bree network
   requests`).

Each host pattern and port is written by the first source that names it, so
no two rules tie and a repository can't change how the organization allows a
host. Rules are hosts, ports and a mode: `inspect` (intercepted HTTPS),
`passthrough` (TLS by server name) or `http`. A request outside the ceiling
fails validation, the build and the sandbox's setup; a narrower ceiling takes
it out of running sandboxes. Every change is written into running sandboxes'
policies, audited and shown on the activity feed. `bree network effective
<task>` shows each rule of a sandbox and why it applies: Substrate answers a
name no rule allows with `NXDOMAIN`, and nothing logs it.

**Tool calls are decided by the organization's tool policy**
(`Bree.Tools.Policy`, [ADR 0018](decisions/0018-mcp.md)), for every tool
alike. Rules name tools (exact, `<server>__*` or `*`) and conditions on the
call's context (agent kind, repository, environment, the role of the person
the agent acts for, whether an extension started it, and the surface its work
came from), and say `allow`, `deny` or `ask`. The most specific rule wins (the
tool pattern first, then the number of conditions); on a tie `deny` beats
`ask` beats `allow`. When no rule applies, a server's switch or the
organization's decides: `all` (the default), `none` or `listed`. A denied tool
isn't listed. An `ask` call waits, up to its rule's timeout (ten minutes by
default), for the person the agent acts for (or owners) to approve it once or
for the session; no answer declines it. In a connected app's conversation the
agent gets only the tools an owner listed for the app, each asks unless listed
as running without asking, and rules can only make that stricter
([ADR 0039](decisions/0039-connected-apps.md), proposed).

**Approvals are one mechanism** ([ADR 0035](decisions/0035-approvals.md)):
tool-call asks, network requests and extension versions are approvals with
the same record (what's asked, the context, who may decide, the expiry, and
the task and conversation they belong to), the same Slack prompt and message
edits, the same API (`/approvals`) and CLI (`bree approvals`), and the same
expiry sweep. Each kind decides who may choose which option and what deciding
does. Each conversation has a page (`/conversations/<id>`) listing its tasks
and pending approvals, where people decide them; surfaces that can't carry a
prompt, such as GitHub, link to it.

Model API traffic follows the same path. The harness holds a placeholder,
and the egress gateway injects the organization's API key, so the key never
enters the sandbox.

**Members' own subscriptions can't be used this way.** Anthropic's terms
forbid third parties from storing or relaying claude.ai credentials, and
OpenAI's ChatGPT-login sharing is a preview limited to open-source and
locally hosted apps. See [reference/harnesses.md](reference/harnesses.md).
Model access is through API keys the customer owns, unless we reach an
agreement with a vendor.

## Identity and multiplayer

### Principals

- **Organization**: the tenant. It owns Bree's configuration, policy, memory
  and audit log. An install hosts any number of organizations, one by default.
  External workspaces (Slack, GitHub, Linear) are its **connections**, not
  columns on the organization.
- **Member**: a human in an organization. A member is linked to their external
  identities (Slack user, GitHub user, Linear user) and to their OAuth grants,
  which the core holds.
- **Bree**: the organization's own agent identity on each surface: a Slack app,
  a GitHub App installation, a Linear agent. Bree uses it for autonomous work,
  and wherever a surface requires a bot actor.
- **Someone a connected app vouches for**: a human principal without a role,
  unless they're also a member. They can use that app's conversations and
  nothing else ([ADR 0039](decisions/0039-connected-apps.md), proposed).
- **Connected app**: the app itself, when it starts work before anyone is
  there, with tools an owner listed for that.
- **Platform agent**: an external agent that uses Bree's API or MCP on behalf
  of a member, with an API credential scoped to that member.

A human can belong to several organizations, so the human's identity is global
and memberships are per organization. That global identity is one of the few
tables that isn't scoped to an organization. People sign in through pluggable
providers (GitHub first, then OIDC and email codes; never passwords), and
signup is closed: a setup code or an
invitation ([ADR 0011](decisions/0011-people-and-sign-in.md)).

### Messages carry the principal

Each message has exactly one **principal**: the member who sent it, or Bree
for autonomous work. An agent acts for the sender of the latest message it
took in: tool calls, egress and commits act as that principal, and steering an
agent makes you the one it acts for. A person's own agent, using their CLI or
token, is that person to Bree. What the agent may do is the intersection of:

- what the principal may do on the target system,
- what the organization's policy allows Bree to do for that principal, and
- what the current intent covers.

### Information flow (a hard multiplayer problem)

A session's **audience** is everyone who can see its conversation, for example
the members of the channel. Anything Bree reads during a session can end up in
front of that audience, and a later message from a different person can ask about
it. So:

- Resources carry a visibility label where the source system provides one: a
  private repo, a restricted Linear team, a DM.
- When a read would bring data into a session whose audience is wider than the
  resource's visibility, the read needs the principal's explicit approval
  ("this will expose `acme/payroll` to #eng"). When in doubt, it is denied.
- A DM with Bree is a session whose audience is one person.
- A connected app's conversation has the audience the app names: members can't
  read it, and owners see that it exists, who acted and which tools ran, not
  its text ([ADR 0039](decisions/0039-connected-apps.md), proposed).

The details are still open. The rule that we fail closed is not.

## Intent

An **intent** is a recorded object. It holds who defined it, what is asked,
its constraints and scope (which repos, issues and environments), its
acceptance criteria and its autonomy level. It can be:

- **one-off**: created implicitly from a request ("fix the flaky test in
  `billing`"), and
- **standing**: work Bree does on its own over time ("keep dependencies
  current in these repos, open PRs, never merge").

Sessions run under an intent. The intent's scope narrows the policy in code.
A session working on `acme/web` can't push to `acme/infra`, whatever the
model decides. When the model wants to go beyond the intent, it asks, and a
human widens the intent or says no.

## Agent-first platform

- The domain layer is Phoenix contexts, with operations shared by the HTTP API
  (JSON, with an OpenAPI spec), the platform MCP server, the CLI and any
  later web UI.
- **Registration and setup are agent-first.** An agent can create an
  organization and obtain a scoped credential through the API. A human claims
  ownership by verifying an email address before anything privileged happens.
  Connecting Slack, GitHub or Linear needs a human's consent anyway, because
  those are OAuth installs, and the platform hands the agent the URL to give
  the human.
- Bree can configure Bree through the same platform MCP, under the same policy
  as any other tool. This is how self-improvement turns into actual changes.
- **Bree discovers what it can do as it needs it**
  ([ADR 0013](decisions/0013-progressive-disclosure.md)). Its prompt is a map
  with a token budget a test enforces. Its tools describe themselves, and a
  tool is offered only to the kinds of agent it names and once what it needs
  (a Slack workspace, network requests turned on) is set up. The capability
  catalog is generated from code: each tool module's entry, a list of what
  people do through the CLI and API (a test checks it covers every API
  route), and procedures. `bree_help` answers an agent's question from it,
  marking each entry available now, needing setup (with the owner's command),
  for another kind of agent, or done by people; `GET /api/v0/catalog` and
  `bree help --json` serve the same catalog. The session prompt tells
  agents to ask `bree_help` before they say no. The core's MCP server sends
  instructions saying what the tools cover and which of the organization's
  MCP servers the agent gets tools from, each with its owner's description,
  and marks a few tools to load upfront, so harnesses that defer MCP tools
  find the rest by searching. The catalog has an entry per MCP server too,
  so `bree_help` can say whether the agent can use it and what's missing.
  Planned: one-line hints the core adds to a turn when a message makes
  something relevant, and discovery evals.
- **Owners can watch an organization's activity live** (`GET /api/v0/activity`,
  `bree activity`, and the page at `/activity?org=<organization>`): Slack
  messages and replies, runs and tool calls, tasks, build steps, the git
  gateway's decisions, each sandbox waking and freezing on Substrate, network
  policy changes and agents' requests for access, and extensions: events routed to workflow instances, deliveries with their calls, waits,
  timers and retries, parked workflow instances, and versions waiting, approved and live.
  An Extensions view shows each workflow instance's state and each delivery's calls, and each extension's
  workflow instances by status and the state they hold against its ceilings. Events
  are published where they happen and reach every node. Substrate has no change
  feed, so while someone follows, the node they're on lists the organization's
  sandboxes a few times a second and reports each change with its exact duration,
  from Substrate's own timestamps.

## Extensions: what the team programs

Bree's core stays small; companies program their own workflow with code
([ADR 0030](decisions/0030-extensions.md), wire contract in
[extension-protocol.md](extension-protocol.md), acceptance tests in
[golden-workflows.md](golden-workflows.md)).

- **Events.** GitHub webhooks about connected repositories, tasks' lifecycle,
  connectors' requests and routed Slack messages are recorded as events with
  their raw payload and an envelope the core vouches for (resources,
  causation), under a gap-free per-organization `seq`.
- **Matching in the core.** Extensions describe their subscriptions from
  code; the core compiles them to data and routes each organization's events
  in order, one router at a time, to workflow instances keyed by the extension's
  key templates, and to the instances' waits.
- **Workflow instances are rows.** Each delivery leases its workflow instance (attempt and token);
  the worker's result applies only while the attempt is current. Effects
  are journaled by delivery and position, so retries don't repeat them.
  Failing deliveries park their workflow instance until an owner acts.
  One with nothing to wait for expires after an idle period, with a final
  delivery to keep itself or say a last word, and each extension has
  ceilings on its workflow instances and their state
  ([ADR 0034](decisions/0034-workflow-instance-retention.md)).
- **Workers** are sandboxed processes speaking the protocol over HTTP; the
  TypeScript SDK (`@breehq/extension`, the extensions repository) is first.
  They act only through the core: tasks, short-lived agents for judgments
  (`agents.run`, agents of kind `run`), GitHub with narrowed tokens, other
  APIs with granted secrets, Slack.
- **Bree hosts them.** An organization's extensions repository is an
  environment Bree builds; a merge to its default branch deploys. Each
  version runs in a sandbox of its own, forked from the build, which the
  core reaches only through its runner and which reaches only the core,
  with its sandbox's identity on every call.
- **People stay in charge.** An owner approves exactly what a version may
  do; clicks act for a person only as the button's intent declared; agents
  author extensions through MCP (guide, event catalog, redacted samples) but
  can't approve them.

## Configuration: what the team builds together

An organization's Bree is made up of skills, instructions, MCP tool
connections, policies, and standing intents. Configuration is versioned and
every change is audited, so the team can see who taught Bree what and roll it
back.

Open question: should a git repository that the organization owns be the
source of truth for configuration, so that changes are reviewed as PRs
(including ones Bree proposes), or should the core be the source of truth,
with optional git sync? Extensions already answer it for code: their
repository is the source of truth, and a merge deploys
([ADR 0030](decisions/0030-extensions.md)).

## Self-improvement

1. **Traces.** Every session records messages, runs, tool calls, approvals and denials,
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

- **PostgreSQL** is the system of record. Work that's a job runs on Oban, on the same database, enqueued in the transaction that records what caused it ([ADR 0028](decisions/0028-coordinator-ownership.md)).
- **Object storage** holds large artifacts: full transcripts, logs and session
  attachments.
- **IDs** are UUIDv7, globally unique, so data can move between cells without
  rewriting IDs.
- **Secrets** use envelope encryption with a data key per organization,
  wrapped by a keyring (a local install key first, a KMS later). Only
  bree-egress can read one back, for injection
  ([ADR 0012](decisions/0012-org-runtime-and-secrets.md)).

## Scaling

We add scaling complexity in stages. Each stage lists what we build at that
point and what we already do earlier so that the step stays cheap.

| Stage | Shape | Keeps the next stage cheap |
|---|---|---|
| **1. Now** | One region. Core nodes in a cluster, each coordinator owned by one of them through a claim in Postgres, its effects fenced ([ADR 0028](decisions/0028-coordinator-ownership.md)). A node that stops drains first: it hands its coordinators to another node while they run. One Postgres, one substrate cluster. | `org_id` on everything, no cross-org queries, UUIDv7, the orchestrator behind an interface, audit as an append-only event stream |
| **2. Growth** | Read replicas; audit and trace tables partitioned by time; ingress and gateway as separate deployments; several substrate clusters | Gateways are stateless and their policy decisions are cacheable; ingress resolves the organization early |
| **3. Cells** | Organizations pinned to cells, each with its own Postgres, core and substrate; a thin global layer for routing, identity and billing; regional cells for data residency | The global identity table stays small; nothing in a cell depends on another cell |

We don't build stage 2 or 3 until there's a measured reason to. We also don't
break the rules that keep them possible.

## Repositories

Bree is several repositories, brought together by a **home repo** (this one).
See [decision 0004](decisions/0004-home-repo.md).

| Repo | Local path | What |
|---|---|---|
| `breehq/bree` | `.` | Home: docs, decisions, the manifest, cross-repo tooling |
| `breehq/bree-core` | `core/` | Control plane (Elixir/Phoenix), including the MCP tool gateway and the platform API, MCP and web UI |
| `breehq/bree-runner` | `runner/` | In-sandbox bridge. Owns the core–runner protocol |
| `breehq/bree-substrate` | `substrate/` | Agent Substrate on Kubernetes, worker pools, sandbox network policy, and the sandbox images |
| `breehq/bree-egress` | `egress/` | Credential provider for Substrate's egress gateway: maps a sandbox to the person its agent acts for, then to a credential. Also `bree-gitgw`, the git gateway ([ADR 0017](decisions/0017-git-providers.md)) |
| `breehq/bree-builder` | `builder/` | Builds environments from `.bree/` definitions on executor pods ([ADRs 0016](decisions/0016-environment-builds.md), [0023](decisions/0023-build-executor.md)) |
| `breehq/bree-cli` | `cli/` | The Go CLI, Bree's first human interface ([ADR 0010](decisions/0010-cli-first.md)): setup, onboarding, configuration and day-to-day use |
| `breehq/bree-infra` | `infra/` | How Bree is installed ([ADR 0029](decisions/0029-installs.md)): the release manifest, the Helm chart, the one-node appliance and, later, cloud modules |
| `breehq/bree-extensions` | `extensions/` | The extensions SDK (`@breehq/extension`, `@breehq/github`), the reference extensions and the template for an organization's extensions repository ([ADR 0030](decisions/0030-extensions.md)) |

Planned, created when their first code lands:

| Repo | What |
|---|---|
| `bree-ops` | Bree's own hosted install, using `bree-infra` like any company: its accounts, state and environments. Private |
| `bree-evals` | Scenario suites, session replays and the harness conformance suite |
| `bree-skills` | First-party skills and playbooks shipped to organizations |
| `bree-site` | bree.bot website and public docs |

`config/repos.yml` is the manifest, and `bin/bootstrap` clones what it lists. `bree-site` is private, so it isn't in the manifest; repos like it go in an optional, gitignored `config/repos.local.yml`.
See [decision 0005](decisions/0005-repository-boundaries.md) for where the boundaries are and why.

The protocol between the core and the runner crosses a repository boundary, so
it is **explicitly versioned**. The runner announces its protocol version when
it connects. The core accepts a declared range of versions and refuses
anything outside it. This also matters in production, where suspended sessions
can resume on runner images older than the core.

## Open questions

- **Model access and business model.** Members' subscriptions are out (see
  above). Do customers bring their own API keys (including through Bedrock or
  Vertex), or do we pursue a reseller agreement with Anthropic and OpenAI?
- **Latency.** How long does a warm-resumed Claude Code or Codex session take
  to deliver its first token and its answer to a trivial chat message? This
  decides how much more we invest in the harness-only path. Measured on the
  dev cluster (2026-11-26): a task's agent makes its first model call about
  2.2 s after the task is created, forked from a warm tag with its database
  running.
- **Atespace per organization.** Does that hold at large numbers of
  organizations, or do we need another way to group them?
- **Runner language.**
- **Source of truth for configuration**: git or the core.
- **Information-flow labels**: what each surface exposes, and the approval
  experience.
