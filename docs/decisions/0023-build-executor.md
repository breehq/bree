# 0023: Bree's own build executor

**Status:** Accepted, 2026-11-29 (proposed 2026-11-28). Supersedes the engine, the step model and the warm stage's role in 0016. Keeps 0016's `.bree/` layout, sources by content, the registry, secrets and tenancy. Builds on 0021 (image services) and 0022 (agents build and move).

## Context
- **A step can't run services.** 0016 compiles steps to BuildKit, where a step is one container running one command. Anything that needs a running database, a search index, an object store or any other service (seeding, generating a schema from a live database, building an index from fixtures, warming a cache that talks to a service) can only happen in the warm stage.
- **The warm stage isn't a cache unit.** Its key is the whole image plus the runtime, so any change to any step reruns it: seeds and everything else in it. Its output is a whole-sandbox snapshot, which can't be stacked under anything else or partly reused.
- **The need is general, not seeding.** A team should be able to say "this step runs with these services, sees these files, is keyed on these, and keeps this," and get a cached, stackable result, for any tool. Mature build-and-CI systems offer exactly this: every step can run services beside it, service state is files, and every step's output is a content-keyed layer later steps build on.
- **What a step sees and what its key covers are separate questions.** Seeding needs the whole application on disk but should rerun only when migrations or seeds change. Today `inputs` decides both.
- **Two kinds of cache are needed.** A pure cache (same inputs, same layer) and an incremental one (start a rerun from the last output, so `bundle install` or `db:prepare` only does what changed).
- **Installs are a Kubernetes cluster.** Bree has to install by bringing up a cluster and applying it, so the executor can't need a VM fleet of its own. Organizations that build rarely should cost nothing between builds.
- **Isolation varies by install.** A company running Bree for itself can run builds in privileged pods. A host serving many organizations needs a VM boundary per organization. The design must allow both and more later, without a rewrite.
- **BuildKit's model is the obstacle,** not its parts. Its content store, snapshotters and differs are what we need; its rule that a step is one container without siblings is what we can't live with.

## Decision

### Steps
A step is a command, run on the layers of the steps it `needs`, optionally with services beside it. Its output is everything it changed, captured after its services stop, as layers keyed by content.

Three things are configured separately for each step:

| Control | Field | Meaning |
|---|---|---|
| Visible | `inputs` | Source files on disk in `/workspace`. Nothing else from the source tree is there. |
| Keyed | `inputs` entries with `key: false` | On disk, but not in the key: the author's bet that they don't change the result. |
| Kept | `outputs` | Paths excluded from the step's layer (`/tmp`, `/var/tmp` and `/run` always), and service data, kept per service. |

### Keys
A step's key is a hash of:
- the builder's rules version;
- its definition, canonicalized: command, environment, working directory, network, services (with their image digests, configuration and the data they start on) and output filter;
- the base image's digest;
- the content IDs of its parents' layers, in order: a digest of each file's path, mode, link target and content, not its times, so a rerun that writes the same files leaves the same ID;
- the content of its keyed inputs: path, mode and blob hash of each.

Resources aren't in the key: they choose where a step runs, not what it makes.

It doesn't cover its parents' definitions or keys. A parent that reruns and produces the same bytes leaves its children cached. A key names a step result; the same key is never built twice in an organization.

### Services and their data
- A step lists the services it runs. A **command service** runs in the step's container. An **image service** runs in its own container from its own image, in the step's network namespace, reachable on localhost (0021).
- An image service declares its `data` path. When a step runs a service, that service's data directory is part of the step's output, as a layer rooted at the data path. A later step that runs the same service starts it on that data.
- Services are started before the command, in the order the step lists them, each waited for by its ready check or port, and stopped gracefully (SIGTERM, then a grace period, then SIGKILL) before anything is captured. A database's files are captured after a clean shutdown.

### Two caches
- **Step results** are pure: found by key, never changed.
- **Tool caches** are incremental. A step names a tool cache; on a miss, it starts from the cache's layers instead of from nothing, and on success its output becomes the cache's next layer. A cache is a base layer plus at most a few increments, rebuilt from scratch when the increments run out or the cache expires. Tool caches are per organization, never decide whether a step runs, and are written only by builds the organization trusts, such as its default branch. They aren't part of any key. A cache is a manifest tagged `tool-cache-<name>` beside the results; an owner can evict one, and an eviction is audited.

### The executor
`bree-executor` runs steps. It's a Go program in the builder's repository, running as a pod.
- **Root file system:** each step's root is an overlayfs mount of its parents' layers, each extracted once into the executor's local cache. The writable layer is the step's output. Overlays are mounted with the kernel's new mount API, so there's no limit on the number of layers, and with `userxattr` where the executor runs in a user namespace.
- **Layers:** OCI layer tarballs (gzip), so images assemble from them without conversion. Overlay whiteouts, as device nodes or as xattrs, convert to OCI `.wh.` entries and back. Hard links, xattrs, file capabilities and modes are preserved.
- **Containers:** runc, from an OCI runtime spec the executor writes, with the default seccomp profile. Each step container's first process is the executor's own init (it reaps and holds the container), and commands run in it with `runc exec`, so services and the command share one container's view. Image services are sibling runc containers joined to the step's network namespace.
- **Network:** each step has its own network namespace, a veth pair to the executor's, and NAT out, behind a firewall that drops private and reserved ranges (cluster internals included). Connections to ports 80 and 443 are redirected to the executor's egress proxy, which reads the host each names (TLS SNI or the HTTP Host header), checks it against the build's egress policy, resolves it itself and connects only to a public address. A step's connections are audited as a summary. A step with `network: false` has loopback only. Steps never receive credentials (rule 2).
- **Copy-on-write for service data:** a service's data directory is an overlay mount with its cached data layers below; its writable layer is what the step keeps.
- **Local cache:** extracted layers by diff ID, per organization, verified against their diff ID, installed atomically, leased while in use and collected least recently used within a size budget and a maximum age. A step's writable layer becomes a cache entry when it's captured, so the next step on the same node doesn't extract it again.

### Where results live
In the organization's repository in Bree's registry:
- **Layers** are OCI blobs.
- **Step results** are OCI manifests tagged by key: the step's layers, its service data layers, and a config holding its outcome. Looking up a key is one manifest request.
- **Environment images** are manifests assembled from the base and the layers of the steps the environment uses. No layer is uploaded twice.

The registry is the cache index. The builder keeps no database of results, so it can scale to zero too.

The builder records when each result is used and deletes those no build has used for the retention period (30 days by default), and tool caches that expired or were evicted; the registry's own collection then reclaims blobs no manifest references, including the layers of steps' inputs, which the builder makes again for each build that needs them. A registry that caches blob descriptors must drop that cache after collecting (the reference registry is restarted), or it reports deleted blobs as present and pushes skip them.

Every step's outcome is a log line with its key, duration, time waiting for an executor and attempts, and a step that reruns logs why: what changed in its key since it last ran in that environment ([ADR 0015](0015-observability.md)). Cache hit rates and step times are queries over those lines.

### Scheduling and scaling to zero
- **The builder plans and schedules,** the executor runs. The builder parses definitions, computes keys, looks results up, and sends the misses to executors in dependency order, in parallel where the graph allows.
- **Executors are pods the builder creates** through the Kubernetes API, leased to one organization at a time. An organization with nothing to build has none. An executor idle for a while is deleted (10 minutes by default; an owner can keep its executors longer). A builder that restarts adopts the executors running.
- **Sizes:** a step's `resources` (CPU and memory) pick an executor of that size class, whose pod requests them, and limit the step's container to them.
- **Only the builder reaches an executor:** its API takes only the token the builder gave its pod, and the NetworkPolicy `bree-executor-ingress`, without which the builder runs no executor, admits only the builder.
- **Builds are jobs** in the builder, by build ID, independent of the request that started them: a dropped connection reattaches and replays the events it missed, a core restart resumes its builds, and a cancel stops the running step. A step whose executor is lost is retried on another (three attempts). Two builds needing the same key run it once; the second waits for the first's result.
- **Locality:** an executor's extracted layers live on a PersistentVolumeClaim of its organization and size, which outlives the pod. With a local StorageClass that binds on first use, the claim's volume stays on its node and the next executor using it is scheduled there, starting warm. An organization running several executors of one size has a claim for each. A claim no executor has used for the cache's maximum age (14 days) is deleted. When no node can take an executor with its claim (the node is gone or full), the builder deletes the claim, since the cache is disposable, and the executor starts cold wherever there's room.
- **Quotas** are the install operator's, set per organization in the builder's configuration, never by the organization: executors at once, of every size (an idle one of another size gives way), and registry storage, the distinct blobs its step results and tool caches reference. The builder measures storage when it collects and before an organization's first build, and refuses a build at the quota. A quota file it can't read refuses every build.

### Isolation tiers
The executor needs one thing from its pod: root over a kernel. How that kernel is shared is the tier, chosen per install:

| Tier | Executor pods | For |
|---|---|---|
| `privileged` | Privileged pods on shared nodes. Steps run as root in runc containers on the node's kernel. | One organization's install, and the dev cluster. |
| `vm` | Pods under a VM runtime class (Kata with Firecracker or Cloud Hypervisor), one organization per pod. Needs KVM on the nodes. | Hosts serving many organizations. |

The executor's code is the same in every tier; the tier decides the pod's runtime class, which nodes it lands on, and whether an executor or a node's cache may ever serve another organization. Only `privileged` is built now.

### Environments and workspaces
- An environment names the steps whose layers make its workspace, and the services its workspaces run.
- **The image** is the base and those layers. Each image service's image gets its data layers on top, at its data path, so a workspace's services start on the data their steps left.
- **The warm stage shrinks to boot and snapshot:** start the services on their data, wait until they're ready, run an optional last command, and tag the snapshot. The expensive work is cached in layers, so a changed environment warms in seconds. Workspaces still fork from a running snapshot.

### Definitions
The format gets a new version, 1. Version 0 keeps working until every definition we know of has moved: the builder runs it as the same graph, with every input keyed and the warm command run as before. Its `caches`, which were the old engine's cache mounts, are refused in favor of `tool-cache`.

### What stays from 0016
`.bree/` and one file per environment; sources by content (and git refs, and workspace archives from 0022); the registry and per-organization repositories; no secrets in steps; tenancy; the warm snapshot.

## Consequences
- BuildKit leaves the system, and so does its daemon. The builder gains a scheduler, and the cluster gains executor pods.
- Steps can do anything a developer's machine does with services running, cached by content, with the key under the author's control.
- Excluding files from a key trades correctness for speed by design. The format says so where it's defined, and a build can be forced to ignore results (`--no-cache`).
- The executor is systems code: mounts, namespaces, runc, whiteouts. Its tests run in a privileged pod in the dev cluster, not only in `go test`.
- An install needs a network plugin that enforces NetworkPolicy, and a StorageClass for executors' caches, ideally local.
- **Open:**
  - The `vm` tier: Kata on KVM nodes, and where each organization's cache lives on them.
  - Credentials for steps through the egress proxy (an organization's CA and egress policy), so a step can fetch from private registries without holding a secret.
  - Docker inside steps, for teams whose setup is a Compose file. Image services cover most of it.
  - Checking the registry quota as results are pushed, rather than when the builder measures.
