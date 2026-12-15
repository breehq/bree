# Deferred work

What we've chosen not to build yet, why, and what should make us pick it up.
Each entry links to where the details live. When you pick one up, remove it
here in the same change. When you defer something, add it here.

Open questions that still need a decision, not just work, are in the ADRs'
**Open** lists and in [architecture.md](architecture.md#open-questions).

## Before real work in real repositories

These belong to the GitHub work, because they depend on how repositories,
branches and pull requests are modeled.

| What | Why it waits | Details |
|---|---|---|
| **Commits by Bree itself.** Its own turns can push with its app, but have no commit identity yet (the app's bot account's noreply address), so git refuses their commits. | The first scheduled or self-started work. | [0017](decisions/0017-git-providers.md) |
| **Building on push,** so a branch's environment is warm before anyone asks, with results as checks. | After pull requests from tasks are in use. | [0017](decisions/0017-git-providers.md) |
| **Closing a run that never ends.** A message the agent takes in after reporting idle for the work it answered would open a run that never closes. Adapters answer at insertion, before the work, so it doesn't happen today. | When it's seen. | [0020](decisions/0020-acp-bridge-runs-direct-tasks.md) |
| **Narrower tokens for a person's own agent:** task scopes only, short-lived. | With the user-facing MCP server. | [0020](decisions/0020-acp-bridge-runs-direct-tasks.md) |
| **More GitHub triggers:** assigning an issue to Bree, labels, review requests. Only mentions start a conversation. | When a team asks. | [0036](decisions/0036-github-conversations.md) |
| **Deleted GitHub comments** keep their text in the conversation. | When it matters to someone. | [0036](decisions/0036-github-conversations.md) |
| **Pull requests from forks.** A task can't start on one; Bree works only on its repository's own branches. | Until a team asks; it needs a push target Bree may not have. | [0019](decisions/0019-tasks-repositories-environments.md) |
| **Who may see a task from another conversation** beyond being able to read its repository. | Information-flow labels. | [0019](decisions/0019-tasks-repositories-environments.md) |
| **Builder image names by repository.** Images are named `orgs/<org>/environments/<name>`, so two repositories' environments with the same name share a name (images are pulled by digest, so they never mix). | Before image retention. | [0019](decisions/0019-tasks-repositories-environments.md) |
| **Dev sign-in** lets anyone who reaches a dev core claim any email, the instance admin's included. It must never be enabled in production. | Dev only. | [0011](decisions/0011-people-and-sign-in.md) |
| **A provider besides GitHub for sign-in** (OIDC, email codes). Until then, GitHub is required in practice. | Before anyone outside us installs Bree. | [0011](decisions/0011-people-and-sign-in.md) |
| **How a production operator gets the setup code.** It's announced on the console, but it carries a secret, so the JSON logs withhold it, and in production the console is JSON. Likely a release command that issues one. | Before the first production install. | [0011](decisions/0011-people-and-sign-in.md), [0015](decisions/0015-observability.md) |

## Slack

| What | Why it waits | Details |
|---|---|---|
| **Context from people who aren't principals.** Messages from unlinked people, people in shared channels and other apps reach the agent only as catch-up context, when someone mentions Bree. | When a team uses Bree in threads with them. | [0024](decisions/0024-slack.md) |
| **Audience checks.** Who can see a Slack conversation isn't computed, so nothing stops content moving from a private thread to a public one. | With Slack tools for agents. | [0024](decisions/0024-slack.md) |
| **Slack tools for agents:** reading another thread, searching, reacting. | When a task needs them. | [0024](decisions/0024-slack.md) |
| **Rate-limit budgets** per workspace and method tier. Each call waits out its own limit, for up to 30 seconds. | When a busy workspace hits limits. | [0024](decisions/0024-slack.md) |
| **Opening files** attached in Slack. The agent is told their names. | When a team asks. | [0024](decisions/0024-slack.md) |
| **Several organizations in one workspace,** with channels mapped to organizations. | When a company asks. | [0024](decisions/0024-slack.md) |
| **A Slack app per organization** for self-hosters who bring their own. | When someone asks. | [0024](decisions/0024-slack.md) |
| **Finding out whether an abandoned post reached Slack.** A post whose server stopped mid-call is given up, not posted again. Slack's stream calls take no metadata to look a post up by, and whether `chat.postMessage` keeps it for a bot token wasn't established. | A missing reply that someone notices. | [0024](decisions/0024-slack.md) |
| **Telling someone a failure notice or a task's status message went missing.** Only replies are swept; the other kinds of post are claimed once. | When one is missed. | [0024](decisions/0024-slack.md) |

## MCP

| What | Why it waits | Details |
|---|---|---|
| **Pushing tool list changes to agents** (`notifications/tools/list_changed`). The tool gateway answers each request on its own, with no stream to push on; agents see a server's new tools when their harness lists tools again. | A harness that keeps a long session and misses tools, or the gateway gaining a stream. | [0018](decisions/0018-mcp.md) |
| **Client ID metadata documents** for registering Bree at an MCP server's authorization server, which 2026-07-28 prefers to dynamic registration. Bree registers dynamically or takes a client id an owner gives. | An authorization server that supports only metadata documents. | [0018](decisions/0018-mcp.md) |
| **Constraints on tool arguments and rate limits** in the tool policy. Rules decide by tool and context. | When a team needs a tool allowed only for some arguments, or limited. | [0018](decisions/0018-mcp.md) |
| **MCP servers per repository,** offered only to agents working there. A rule limited to repositories does it today. | When rules for that get unwieldy. | [0018](decisions/0018-mcp.md) |
| **Knowing a person-authorized server's tools before anyone links.** Its tools are listed once someone has linked and listed them. | When it confuses people. | [0018](decisions/0018-mcp.md) |
| **Keepalives while a tool call waits for approval.** The egress tunnel closes a connection idle for 5 minutes, so a longer wait can be cut; the retry then attaches to the same approval, but the agent waits again. The core's MCP endpoint answering with SSE and sending progress would keep it open. | When asks routinely wait longer than 5 minutes. | [0018](decisions/0018-mcp.md) |
| **A proxy of its own for MCP calls,** out of the core's request path. A call waiting for approval holds a request to the core open for up to its timeout. | Volume, streaming results, or long waits that strain the core. | [0018](decisions/0018-mcp.md) |
| **A user-facing MCP server** offering the task functions (start, list, steer, stop, follow) to people's own agents, authenticated as the person. The CLI does this until then. | After the CLI flow has been used for a while. | [0020](decisions/0020-acp-bridge-runs-direct-tasks.md) |

## Approvals

| What | Why it waits | Details |
|---|---|---|
| **Approval in the conversation** where the work was asked for (the Slack thread), not only in direct messages. GitHub conversations link to the conversation page instead, since a repository may be public. | When a team asks. | [0035](decisions/0035-approvals.md) |
| **Per-organization expiry and limits** for approvals. Tool calls take their rule's timeout; network requests' limits are install config. | When a team asks. | [0035](decisions/0035-approvals.md) |

## Network access

| What | Why it waits | Details |
|---|---|---|
| **Refused names, reported.** Substrate's DNS relay answers a name no rule allows with `NXDOMAIN` and logs nothing. The runner could notice resolution failures and report them; for now `bree network effective` and the agent's `network_policy` tool show what's allowed. | When people can't tell why something failed. | [0033](decisions/0033-network-access.md) |
| **Private addresses refused by address.** Bree refuses names under private suffixes, but the egress gateway dials whatever a name resolves to, so `*`, a broad wildcard or a name pointing at a private address reaches the gateway's network. Installs restrict that network with a NetworkPolicy until Substrate's policy can deny address ranges. | Substrate support for address ranges, or a first install that allows `*`. | [0033](decisions/0033-network-access.md) |
| **Protocols beyond HTTP and TLS.** Substrate supports TLS passthrough and nothing else beyond HTTP. A rule's mode is where another protocol would go. | Substrate support, and a team that needs one. | [0033](decisions/0033-network-access.md) |
| **Building again after the ceiling widens.** A build refused for its requests fails; an owner builds it again (`bree git repos build`) or the next push does. | When it's a nuisance. | [0033](decisions/0033-network-access.md) |
| **Per-organization limits on requests** (expiry, pending and hourly limits are install config). | When a team asks. | [0033](decisions/0033-network-access.md) |

## Before other organizations build on Bree

Tenant isolation in the build path. Each of these touches the [rules](../AGENTS.md#rules).

| What | Today | Details |
|---|---|---|
| **The `vm` isolation tier:** executor pods under a VM runtime class (Kata on KVM nodes), one organization per pod, and where each organization's layer cache lives on those nodes. | Privileged executor pods on shared nodes: fine for one organization's install. | [0023](decisions/0023-build-executor.md) |
| **Registry logins per organization on every registry,** so an executor can read and write only its organization's repositories, and TLS. Options: the builder as the registry's token service (it signs scoped tokens; layers still go straight to the registry), a repository per organization on Artifact Registry. Not a proxy: images are gigabytes, and the builder would carry every layer. | On ECR (`--registry-auth=ecr`) each executor's session is limited to its organization's repositories. With `docker-config` and `gar`, every executor gets one login that reaches every organization's images. Fine with one organization per install; revisit when an install on a non-ECR registry wants several. Nodes pull with the registry's credentials through a credential provider plugin, and steps can't reach the registry. Plain HTTP in dev (Substrate allows that only from localhost registries). | [0016](decisions/0016-environment-builds.md), [0023](decisions/0023-build-executor.md) |
| **A production Substrate role** that can create atespaces, templates, sandboxes and tags, and nothing more. | In dev the core is Substrate's bootstrap owner. | [0012](decisions/0012-org-runtime-and-secrets.md) |
| **The router's Ed25519 client-certificate gap,** fixed upstream or bridged by a sidecar. | `dev/router-bridge` in dev. | bree-core `docs/first-slice.md`, [reference/substrate.md](reference/substrate.md) |
| **Harness permissions.** Claude Code approves its own tool use in task sandboxes; decide whether the core should see these requests. | The sandbox and gateways are the boundary. | bree-core `docs/first-slice.md` |

## Extensions

| What | Why it waits | Details |
|---|---|---|
| **Worker pools.** A hosted version runs in one worker, which handles its deliveries concurrently (ten leases per extension at most). A pool scaled with the queue, and workers spread across Substrate workers, wait. | When one worker's queue or latency shows. | [0030](decisions/0030-extensions.md) |
| **Organization tools** from extensions, offered to any agent by policy. Only provenance-scoped tools exist. | With ADR 0018's tool policy. | [0030](decisions/0030-extensions.md), [0018](decisions/0018-mcp.md) |
| **Synchronous decision hooks** (allow a tool call, choose a task's model). Slack routing is by grant instead. | A workflow that needs one. | [0030](decisions/0030-extensions.md) |
| **Golden workflow tests in CI.** They need node and the extensions repository built; they're excluded from the default `mix test`. | When the extensions repository is published. | bree-core `test/golden/` |
| **Queued task starts** at an extension's concurrency limit; today the start is refused with `retry_after`, and extensions retry on a timer. | When retrying proves awkward. | [0030](decisions/0030-extensions.md) |
| **Partitioned event storage.** Raw events are pruned after 72 hours by a job. | When the events table's size or pruning cost shows. | [0030](decisions/0030-extensions.md) |

## Environments

| What | Why it waits | Details |
|---|---|---|
| **Reading `docker-compose.yml`** into image services: image, command, environment, healthcheck as `ready`, refusing `build:`, privileged containers, host mounts and custom networks with a reason. | Image services first; then the first team with a Compose file. | [0021](decisions/0021-image-services.md) |
| **Volumes for image services,** and files shared between a service and the workspace. | A service whose data must outlive its container, or that the workspace must read. | [0021](decisions/0021-image-services.md) |
| **Start order between services** (`after`). | Services that need each other at start. A step already starts its services in the order it lists them. | [0021](decisions/0021-image-services.md) |
| **Moving a session between harnesses** (Claude Code to Codex). Each harness carries only its own sessions; ACP has no portable session. | A team that wants to switch a running task's harness. | [0022](decisions/0022-agents-change-their-environment.md) |
| **Moving without copying.** A move fetches history from origin and streams the agent's own work through the core. The workspace could instead live on a `durableDir` volume: suspend the sandbox, point it at the new build's template with `UpdateActor`, which keeps volumes, and resume. The questions are in the [spikes](spikes/README.md#open-functional-questions). | Moves that carry gigabytes the agent made (build outputs, datasets), or moves too slow for the agent's work. | [0022](decisions/0022-agents-change-their-environment.md) |
| **Per-service resource limits.** gVisor runs every container under one limit; microVMs would enforce each. | Workspaces on microVMs, or a service that starves its workspace. | [spike 0008](spikes/0008-service-containers.md) |
| **Docker inside steps,** for teams whose setup is a Compose file of their own images. Image services cover official images. | A team whose services are images they build. | [0023](decisions/0023-build-executor.md) |
| **Combining a service's data from two branches of the graph.** Refused: two databases' files can't be merged. A step could instead restore one branch's data and replay the other's step. | A definition that needs it. | [0023](decisions/0023-build-executor.md) |
| **Short-lived credentials for steps by federation** (OIDC tokens a step trades with a cloud or registry), instead of stored secrets. | A team whose cloud or registry accepts federated identity. | [0025](decisions/0025-build-secrets.md) |
| **Git dependencies through the git gateway,** as the build's principal, instead of a stored token. | A private git dependency that a stored token can't serve well. | [0025](decisions/0025-build-secrets.md) |
| **Telling a task agent about a build an owner approved.** The approval starts a new build of the task's source; the agent isn't told. | A task that waits on an approved build. | [0025](decisions/0025-build-secrets.md) |
| **MCP tools for secrets:** list them and their grants, never values. | An agent that needs to know which secrets exist. | [0025](decisions/0025-build-secrets.md) |
| **Limiting an agents' grant to people,** so only agents working for certain people use a credential. Today a grant limits repositories. | A credential some members' agents shouldn't use. | [0025](decisions/0025-build-secrets.md) |
| **An organization's own step egress policy.** Steps reach any public host by the install's policy. | An organization that wants to narrow it. | [0023](decisions/0023-build-executor.md) |

## Durability and lifecycle

| What | Today | Pick up when |
|---|---|---|
| **Builds that survive a builder restart without rerunning their in-flight steps.** | A build is a job in the builder, kept while it runs: a dropped connection reattaches for as long as the build makes progress, and a sweep, each minute, resumes builds that no live core instance owns. The builder drains before it stops; a builder that dies loses the job, and the core runs the build again, its finished steps cached. | Builds long enough that rerunning a step hurts, or more than one builder. |
| **A shorter eviction wait.** An agent at work when its sandbox is evicted gets up to 90 seconds to end its run or start a tool call before it's suspended ([0028](decisions/0028-coordinator-ownership.md)). | 90 seconds, configurable. A tool call already under way when the signal arrives isn't recognized as a good moment. | Measurements of how each harness takes a model call cut by a suspend, and of how long a synchronous suspend takes. |
| **Waiting for a worker after an eviction, across a change of owner.** A message for a sandbox woken after an eviction waits up to 30 minutes for a worker with room; the node that suspended it remembers that, another doesn't. | Two minutes on any other node. | A pool replaced with too little spare capacity for that to hold. |
| **A build's warm sandbox whose runner has seen an epoch the database lost.** An agent's owner re-acquires its claim past it ([0028](decisions/0028-coordinator-ownership.md)); a build that carries a warm command on in such a sandbox fails with the runner's refusal. | Fails the build. | A failover that isn't synchronous, on an install that builds often. |
| **A credential decision cache for a Postgres outage.** Every model call asks the core for its credential, and the core asks Postgres. | Denied with 503 while the database is away; serving resumes when it's back. | A measurement of how the harnesses retry a refused model call showing runs fail in a failover. |
| **Handing a build's run over while it runs.** It's stopped and resumed by another node, which reattaches to the builder and to a keyed warm command. | Resumed, not handed over. | A build step that can't be resumed and is long enough to matter. |
| **Oban's notifier over the cluster** (`Oban.Notifiers.PG`), which a pooler in transaction mode needs. | Postgres `LISTEN/NOTIFY`. | A connection pooler in front of Postgres. |
| **Collecting what nothing uses:** templates, warm tags, environment images, source blobs, old conversations' sandboxes, and sandboxes a restart orphaned in the middle of a move. Tags need reference counts so a borrowed tag is never deleted. | Nothing is collected; each refresh of a default branch's snapshot (0026) adds a template and a tag. | Storage or Substrate object counts start to matter. |
| **Warm inputs copied into the warm sandbox,** not built into the image, so a refresh that changes only them reuses the template and pays only the warm stage (0026). | Each refresh boots a new template, about half its time in the dev cluster. | Refreshes slow enough that tasks start from snapshots far behind the default branch. |
| **Rebuilding warm tags after a Substrate runtime upgrade,** since memory snapshots can degrade to cold boots. | Not detected. | Before the first Substrate upgrade on a live install. |
| **Deleting an organization's runtime, builds still in use, and organizations.** | None of these can be deleted. | [0012](decisions/0012-org-runtime-and-secrets.md), [0019](decisions/0019-tasks-repositories-environments.md) |
| **Retention** for agent events (the runner's and the core's copy), audit events and logs. | Kept forever (logs 14 days in dev). | [0015](decisions/0015-observability.md) |
| **Removing members, transferring ownership, recovering an account.** | Not built. | [0011](decisions/0011-people-and-sign-in.md) |

## Scale

Build these when a measurement says so ([scaling posture](../AGENTS.md#scaling-posture)).

| What | Today | Signal |
|---|---|---|
| **Source blobs in object storage,** so the builder runs more than one replica. | Files on the builder's disk, one replica. | A second builder, or disk pressure. |
| **Registry quotas checked as results are pushed,** and counting environment images and copied service images. | Measured when the builder collects (every 6 hours) and before an organization's first build, counting its step results and tool caches; builds between measurements can pass the quota. | An organization going well past its quota between collections. |
| **A per-organization grouping other than one atespace each.** | One atespace per organization. | Large numbers of organizations ([architecture](architecture.md#open-questions)). |

## Agent-first factory

| What | Today | Details |
|---|---|---|
| **Build logs as queryable records.** | Streamed to the caller; not stored. | [0015](decisions/0015-observability.md) |
| **Metrics and traces,** such as build durations, cache hit rates and time to a task's first model call. | Logs only. | [0015](decisions/0015-observability.md) |
| **The CLI's API client generated from the core's OpenAPI spec,** with a contract test. | Hand-written. | bree-cli `docs/design.md` (P1) |
| **Starting the harness during the warm stage,** to cut about a second from a task's start. | A task's agent makes its first model call about 2.2 s after the task is created. Not worth the complexity now. | Measured 2026-11-26 |

## Data stores

Postgres is the default for relational, organization-scoped records that need
row-level security. Before adding a kind of data, check whether its volume or
access pattern wants another store: logs go to VictoriaLogs, and source blobs
to content-addressed storage. Candidates to revisit: agent events at volume,
build job queues, and blobs in object storage.
