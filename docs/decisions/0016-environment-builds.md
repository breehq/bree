# 0016: Environment builds

**Status:** Accepted, 2026-11-26. Amended by 0019: builds come only from commits fetched from repositories, and uploads of local files are gone. Amended by 0021: a service can be a container from its own image. Amended by 0022: builds are reused by digest, a push builds what changed, and a task agent builds from its workspace. Superseded in part by 0023: steps run on Bree's own executors, and BuildKit, its daemons and zot are gone. Amended by 0025: a step receives a secret its organization granted, at egress or, in trusted builds, as a file. Builds on 0014 (environments), 0012 (secrets, runtimes) and 0009 (tenancy). Evidence: spikes [0005](../spikes/0005-buildkit-environment-builds.md), [0006](../spikes/0006-warm-postgres.md), [0007](../spikes/0007-content-addressed-upload.md).

## Context
- Bree is only as good at development work as the workspaces it works in. A workspace needs the project's toolchain, its dependencies, its services and seeded data, and it must start fast and be the same every time.
- An environment (0014) defines a workspace. Today every environment is the install's one sandbox spec, so a project can't describe its own.
- Teams already keep this knowledge in Dockerfiles, devcontainers, CI configs and setup scripts. The one kind of environment that has to exist is **deterministic and lives with the code.**
- **Caching:** builds have to be cached by content, so an unchanged step never reruns. Without that, rebuilding an environment on every change is too slow to use.
- **Warm starts:** Substrate can resume a sandbox from a memory snapshot, so a workspace can start with its services already running and seeded (spike 0006). Few tools can do that.
- **CI shape:** the same machinery (a graph of cached steps in a sandbox, with services) is what CI runs on. We don't build for CI, but we mustn't make it impossible.

## Decision

### `.bree/` and environment definitions
- A repository describes itself in a `.bree/` directory.
- Each file in `.bree/environments/` defines one environment, named after the file: `.bree/environments/web.yml` is `web`. A repository can define any number of them.
- `.bree/` will hold other Bree configuration later. Only `environments/` is defined now.
- The format is specified in [reference/environment-definitions.md](../reference/environment-definitions.md).

**Vocabulary:**

| Term | Meaning |
|---|---|
| **environment** | A definition |
| **build** | One evaluation of an environment against one source tree |
| **step** | A node in the build's graph. Not "task", which is Bree's agent work |
| **inputs** | The files a step declares |
| **needs** | The steps whose output a step builds on |
| **layer** | A step's output |
| **cache** | A mutable tool cache |
| **service** | A long-running process, such as a database |
| **warm** | The final stage, which starts services and seeds them |
| **workspace** | A running copy of an environment |

### The build graph
- **What a step sees.** Each step runs a command on the base image merged with the layers of the steps it needs. Its workspace holds only the files it declares as inputs: an undeclared file isn't there, so a step can't depend on it by accident. Its layer is what it changed, nothing more.
- **What a step's key covers:**
  - its own definition (command, environment, settings);
  - the base image digest;
  - the content of its declared inputs;
  - the content of its parents' layers.

  Keys follow content, not parents' definitions, so a step stays cached when a parent reruns and produces the same bytes. The same inputs give the same key, and the key names the layer.
- **Tool caches** (package downloads, compiler caches) are separate from layers: mutable, never part of a key, and written only by builds the organization trusts, such as its default branch. They speed up a step that has to rerun; they never decide whether it does.
- **The image** is the base merged with every step's layer.

### The engine
- **Builds compile to BuildKit.** Bree's own step graph, parsed from `.bree/`, compiles to BuildKit's LLB. BuildKit provides content-keyed execution, merges and diffs of layers, OCI images, and a cache it can export to a registry. Parents are passed to a step through a content-keyed copy (spike 0005).
- **`bree-builder` is the only client.** It's a Go service in its own repository (`bree-builder`), and it holds the one `.bree` parser. The CLI validates definitions through the API, which asks the builder, so there's a single parser and the CLI stays thin. No tenant reaches a BuildKit daemon or chooses a frontend.
- **Each organization has its own BuildKit daemon,** kept warm on its own disk and started from the registry cache when it's new. BuildKit has no notion of tenants. Daemons run rootless where nodes allow it, on nodes set aside for builds.
- **The core orchestrates and the builder executes.** The core records builds and their steps, asks the builder to run them, and owns everything on Substrate. The builder never calls Substrate.

### The warm stage
After the image is built, the core makes it the environment's template, then runs the warm stage in a sandbox from that template:
1. It starts the declared services.
2. It runs the warm command, for example migrations and seeds.
3. It suspends the sandbox and tags the snapshot.

Workspaces fork from that tag with their services already running (spike 0006).

- **Keys.** A build's key covers its image digest (warm inputs are a layer of it), its runtime (services, the warm stage, resources) and the install's sandbox spec. Images get a fixed creation time, so an unchanged build has the same digest, and a build whose key matches a ready one reuses that build's template and tag without warming again.
- **Scripts stop at the first failure.** Steps and the warm stage run with `sh -e`.
- **Seeded data lives here, not in image layers.** A data directory in a layer is copied whole on its first write.
- **Resets.** A definition can keep a template database for resets inside the workspace.
- **Tag lifetimes.** The core reference-counts tags, so a tag that workspaces still borrow is never deleted.

### Sources: uploaded by content
- A build runs against a **source tree**, which the CLI uploads by content (spike 0007). The builder reads the definition from the tree, so a build is a function of the tree alone. The CLI hashes the working tree as git sees it, uploads only the blobs and directory nodes the server lacks, and names the tree by its digest.
- This is how the CLI builds and runs from uncommitted changes without a push. Git refs as sources come later, using the same tree format.
- Blobs are stored per organization and are never deduplicated across organizations.

### The registry
- Images and build caches go to an in-cluster OCI registry, zot, under per-organization namespaces.
- The core mints short-lived per-organization registry tokens.
- The registry serves TLS from a CA that Substrate's workers trust.

### Secrets and the network
- **No step receives a secret** (rule 2). A step that needs a credential (a private package registry, a private git dependency) gets it injected at egress, exactly as agents do (0006, 0012). Amended by 0025: egress credentials, and mounted secrets in trusted builds.
- **Steps run with an egress policy** generated from the organization's policy and the definition. Network access makes a step non-hermetic, so definitions should pin what they fetch, for example with lockfiles.

### Tenancy
Daemons, the build cache, blobs, registry namespaces, templates and tags are all per organization. Nothing built for one organization can satisfy another's cache.

### CI and CD
We don't build CI features: checks, statuses, test reports, deployment pipelines. We keep the door open to them:
- the graph is general;
- a step's outcome and outputs are recorded generally;
- nothing assumes an agent is the consumer;
- the engine sits behind Bree's own graph.

A later CI feature should be able to reuse builds, steps, caches and the warm stage unchanged.

### Other kinds of environment
- `.bree` definitions are the deterministic kind.
- Later kinds compile into the same graph, so they share its caching and the warm stage:
  - importing `devcontainer.json`;
  - a prebuilt image;
  - Nix as a step type.
- The install's default sandbox spec (0012) remains the environment of last resort.

## Consequences
- **New pieces:**
  - the `bree-builder` repository and service;
  - per-organization BuildKit daemons on build nodes;
  - zot;
  - a blob store for sources;
  - builds in the core (with their steps, statuses and resulting image, template and warm tag; logs stream to the caller and to the log store, and aren't kept in the core's database);
  - CLI commands to build from local files.
- **Environments gain a source.** An environment comes from a `.bree` definition, or from the install spec as today. Environments with a definition record which repository path and tree they were built from (repositories arrive later, ADR 0014).
- **Specs carry what Substrate needs.** Definitions declare what workspaces need at run time, such as resources and Linux capabilities: Substrate drops capabilities by default, and Postgres needs some (spike 0006).
- **Open:**
  - Rootless BuildKit on real nodes.
  - Substrate workers pull images with node-level credentials only, so isolation between organizations' images rests on the core choosing digests. Revisit this with Substrate upstream.
  - Memory snapshots can degrade to cold boots after a Substrate runtime upgrade, so warm tags need rebuilding when the runtime changes.
  - How a workspace receives the full source tree, given that the warm stage saw only its declared inputs.
  - Build logs as queryable records (0015).
  - Collecting tags and templates no build points to any more.
