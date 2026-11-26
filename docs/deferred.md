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
| **The full source in a workspace.** A workspace has only the warm stage's declared inputs, so a task agent can't see the code. | How the source arrives (a checkout of a ref, or the uploaded tree) depends on the repository model. | [0016](decisions/0016-environment-builds.md) |
| **Repositories, and building from git refs.** An environment knows nothing about the repository and path it's built from; builds come only from local uploads. | The GitHub integration. | [0014](decisions/0014-environments.md), [0016](decisions/0016-environment-builds.md) |
| **Trial builds.** Every ready build becomes its environment's build for everyone, so only owners build. People need to build their changes without changing the team's environment, and promote a build separately. | Branches and pull requests will shape it. | [0016](decisions/0016-environment-builds.md) |
| **Per-principal credentials,** such as a person's GitHub token, keyed by the running turn's principal. | The GitHub integration. | [0012](decisions/0012-org-runtime-and-secrets.md) |
| **A provider besides GitHub for sign-in** (OIDC, email codes). Until then, GitHub is required in practice. | Before anyone outside us installs Bree. | [0011](decisions/0011-people-and-sign-in.md) |
| **How a production operator gets the setup code.** It's announced on the console, but it carries a secret, so the JSON logs withhold it, and in production the console is JSON. Likely a release command that issues one. | Before the first production install. | [0011](decisions/0011-people-and-sign-in.md), [0015](decisions/0015-observability.md) |

## Before other organizations build on Bree

Tenant isolation in the build path. Each of these touches the [rules](../AGENTS.md#rules).

| What | Today | Details |
|---|---|---|
| **A BuildKit daemon per organization,** on build nodes, rootless where nodes allow. | One privileged daemon for everyone (rootless BuildKit fails in kind under rootless Docker). | [0016](decisions/0016-environment-builds.md), [spike 0005](spikes/0005-buildkit-environment-builds.md) |
| **Step network access through Bree's egress gateway.** | Steps with `network: true` reach the internet directly. | [0016](decisions/0016-environment-builds.md) |
| **Registry auth and TLS, a namespace per organization,** and image isolation that doesn't rest only on the core choosing digests. | Plain HTTP zot; workers pull with node-level credentials (Substrate allows plain HTTP only from localhost registries). | [0016](decisions/0016-environment-builds.md) |
| **Trusted-only writes to shared tool caches,** so one build can't poison another's cache. | Any build in the organization writes to its caches. | [0016](decisions/0016-environment-builds.md) |
| **A production Substrate role** that can create atespaces, templates, actors and tags, and nothing more. | In dev the core is Substrate's bootstrap owner. | [0012](decisions/0012-org-runtime-and-secrets.md) |
| **The router's Ed25519 client-certificate gap,** fixed upstream or bridged by a sidecar. | `dev/router-bridge` in dev. | bree-core `docs/first-slice.md`, [reference/substrate.md](reference/substrate.md) |
| **Harness permissions.** Claude Code approves its own tool use in task sandboxes; decide whether the core should see these requests. | The sandbox and gateways are the boundary. | bree-core `docs/first-slice.md` |

## Durability and lifecycle

| What | Today | Pick up when |
|---|---|---|
| **Builds as durable jobs:** reattaching to a running build's events, retrying after a core restart, cancelling. | A build runs in a core process; a restart fails it ("build again"). Losing the CLI's connection doesn't stop it, but nothing can reattach. | Builds take long enough that people lose them, or the core runs more than one node. Choose the job system deliberately ([data stores](#data-stores)). |
| **Collecting what nothing uses:** templates, warm tags, images, source blobs, and old conversations' and tasks' actors. Tags need reference counts so a borrowed tag is never deleted. | Nothing is collected. | Storage or Substrate object counts start to matter. |
| **Rebuilding warm tags after a Substrate runtime upgrade,** since memory snapshots can degrade to cold boots. | Not detected. | Before the first Substrate upgrade on a live install. |
| **Deleting an organization's runtime, environments still in use, and organizations.** | None of these can be deleted. | [0012](decisions/0012-org-runtime-and-secrets.md), [0014](decisions/0014-environments.md) |
| **Retention** for agent events (the runner's and the core's copy), audit events and logs. | Kept forever (logs 14 days in dev). | [0015](decisions/0015-observability.md) |
| **Removing members, transferring ownership, recovering an account.** | Not built. | [0011](decisions/0011-people-and-sign-in.md) |

## Scale

Build these when a measurement says so ([scaling posture](../AGENTS.md#scaling-posture)).

| What | Today | Signal |
|---|---|---|
| **Source blobs in object storage,** so the builder runs more than one replica. | Files on the builder's disk, one replica. | A second builder, or disk pressure. |
| **Tree manifests of directory nodes,** and a hash cache in the CLI. | One flat manifest; the CLI rehashes every file. | Repositories past about 100k files ([spike 0007](spikes/0007-content-addressed-upload.md)). |
| **Streaming uploads through the core.** | The core reads a file (up to 256 MiB) into memory before passing it on. | Large files in sources, or memory pressure on the core. |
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
