# Spike 0005: Building an environment with BuildKit

**Date:** 2026-11-26 · **BuildKit:** v0.35.1 · **zot:** v2.1.23 · **Cluster:** as in [0001](0001-substrate-smoke.md) · **Code:** `dev/spikes/0005-buildkit/` at 9fec959 (since removed)

## Question
Can an environment, written as a DAG of steps with declared inputs, compile to BuildKit LLB and get the caching we want?
- A step reruns only when its declared inputs or its parents' output change.
- Files a step doesn't declare don't affect it.
- A fresh builder starts warm from a registry cache.
- The image lands in an in-cluster registry.

## Setup
- zot and buildkitd ran as StatefulSets in a `bree-spike` namespace (`cluster.yaml`). zot used plain HTTP with no auth, and a single daemon served everything.
- A Go client (`main.go`) compiled five steps to LLB:
  - `tools`: installs PostgreSQL 17 and has no inputs.
  - `deps`: declares `package.json`.
  - `app`: needs `deps` and declares `src/**`.
  - `gen`, and `consume`, which needs `gen`.
- How each step compiled:
  - **Inputs:** the step's declared files only, copied into `/work` with `llb.Local` and include patterns.
  - **Root filesystem:** the base merged with its parents' layers (`llb.Merge`).
  - **Its own layer:** `llb.Diff` of the root before and after the command, so the layer holds only what the step changed, not its inputs or parents.
- The image is the base merged with every step's layer. It was pushed to zot together with a `mode=max` registry cache.

## Results

| Run | Change | Total | Steps that ran |
|---|---|---|---|
| R1 | cold | 8.6 s | all five |
| R2 | nothing | 1.8 s | none |
| R2b | `README.md`, which no step declares | 1.1 s | none |
| R3 | `src/a.js` | 1.8 s | `app` |
| R4 | `package.json` | 5.4 s | `deps`, `app` |
| R5a | `gen`'s command text, same output, default keys | 4.4 s | `gen`, **`consume`** |
| R5c/d | the same change, parents passed through a content-keyed copy | 1.6–1.8 s | `gen` only |
| R6 | daemon state wiped; cache imported from zot | 3.3 s | none |

## What this means
- **Declared inputs work as cache keys.** Only the files a step declares are in its workspace, and only they change its key: R2b, R3 and R4. A step can't read an undeclared file, because the file isn't there. A missing declaration fails the step instead of serving a stale hit.
- **BuildKit keys a step on its parents' definitions, not their bytes.** In R5a, `consume` reran even though `gen` produced identical bytes. Taking each parent's layer through a file copy (`llb.Copy` into scratch) fixes this, because a copy's key is the checksum of what it copies: in R5c/d `consume` stayed cached. The cost is a real copy of the parent's layer, so measure it with large layers before relying on it everywhere.
- **The registry cache makes builders disposable.** A wiped daemon rebuilt everything from zot's cache in 3.3 s (R6). Builders can be warm pools without being precious.
- **Rootless BuildKit didn't run here.** kind under rootless Docker leaves no subordinate ID range for rootlesskit to map (`newuidmap: Operation not permitted`). The spike used the standard daemon, which is still unprivileged on the host here. Rootless needs a real node; check it on the bare-metal machine (see the open questions in the [index](README.md)).
- **Substrate pulls plain HTTP only from `localhost`.** atelet allows insecure pulls only for local registries (`internal/imagecache/imagecache.go`, `parseRef`), so an in-cluster zot needs TLS from a CA the workers trust. In production it would have TLS anyway. Dev needs a decision: put zot behind the `localhost` rewrite, or give it a certificate.

## Still to measure
- The cost of content-keyed parent copies on large layers, for example a 2 GB `node_modules`.
- Merge and Diff with real toolchains, and deletions carried through a merge.
- Builds running from a large uploaded tree (spike 0007).
- Concurrency: several environments of one organization building at once on one daemon.
