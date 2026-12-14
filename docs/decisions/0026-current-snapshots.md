# 0026: Workspaces start from a current snapshot, without waiting

**Status:** Accepted, 2026-11-30. Amends 0022 (which build a task starts from, and what a push builds) and 0023 (what the warm stage holds). Builds on 0016's warm snapshot.

## Context
- **Warm runs before the checkout.** A build's warm stage runs once, in a sandbox that becomes the snapshot every workspace forks from. A task's repository is cloned into `/workspace` after the fork, because tasks of many commits share one snapshot. So a dev server started in warm can't serve the repository: the files aren't there yet.
- **Warm inputs put files there.** The builder adds the files `warm.inputs` match to the image, at `/workspace`. A server started on them is running the right code when they match the task's commit, and the checkout writes the same files over them. Servers that reload changed files (Rails, Vite, most dev servers) then follow the agent's edits.
- **Keying on them means waiting.** Warm inputs are part of the environment's digest, so every commit that changes them needs a build of its own: in the dev cluster, about a minute from push to snapshot (a template boot, then the warm stage), and longer for a real application. A task wants the build of its commit, so on a busy default branch a task started soon after a push waits for one.
- **Most changes don't need a new snapshot to be correct.** A snapshot a few commits old, with the task's checkout on top, is right whenever the server reloads what changed. Only some changes need a new one: dependencies, configuration read at boot, anything the warm stage computes from the files.

## Decision

### Warm inputs outside the key
- **`key: false` on a warm input** means what it means for a step: the files are there, but not in the key. They're in the image at `/workspace`; a change to them doesn't change the environment's digest. Patterns apply in order and the last one matching a file decides.
  ```yaml
  warm:
    run: bin/dev-server
    inputs:
      - {path: "**", key: false}
      - Gemfile.lock
      - config/**
  ```
  This is a bet the author makes, as for steps: an unkeyed file must be one the warm stage's processes reload, or don't read at all.
- **Each environment has two digests.** The *digest* covers what the image and the warm stage depend on (the definition, the keyed inputs, the agent layer, the build rules). The *contents* also cover every file the warm inputs match, keyed or not: what the snapshot holds. The builder reports both for every source it reads.

### Which build a task starts from
- **The newest ready build of its digest,** whichever commit it was built from. When none is ready, one of that digest still building; when there's none, a new build.
- **The checkout brings the files up to the task's commit.** The first checkout of a workspace replaces the snapshot's files with the commit's, and removes files git doesn't ignore that the commit doesn't have. A move does the same, keeping the paths the agent carried. Ignored files the warm stage made (logs, caches, `tmp/`) stay.

### Keeping the default branch's snapshot current
- **A push to the default branch builds each environment whose contents no build holds,** as Bree, in the background, as well as each whose digest has none (0022). Pushes to other branches build only new digests: tasks there start from the default branch's snapshots of their digest and check out their own commit.
- **One refresh at a time.** A push that arrives while an environment's last refresh is still building marks it behind and builds nothing. When a build that's behind ends, ready or failed, the core reads the branch again and starts the next refresh if its head has contents no build holds. A burst of pushes builds the first and the last.
- **A changed digest is never delayed.** A push that changes an environment's digest builds it at once: tasks of that digest have no snapshot until it's ready.

## Consequences
- **Code-only changes on a busy default branch cost nobody any time.** A task starts at once, from a snapshot at most a refresh behind, with its services and servers running. The background refresh keeps that gap to the commits since the last one.
- **Changes to keyed files still wait,** for tasks started before their build is ready. Those are dependency, configuration and seed changes, which are rarer and need the new build to be correct.
- **A snapshot's processes can have loaded files older than the task's commit.** A server that doesn't reload them serves stale code; the author keys what it can't reload. Two workspaces of the same commit can start from different snapshots, so their processes' history differs, never their files.
- **Every refresh is a new image and template.** Until superseded templates are collected, they accumulate (see [deferred](../deferred.md)).
- **Open:**
  - Collecting superseded templates and warm tags once no sandbox uses them.
  - Copying warm inputs into the warm sandbox instead of the image, so a refresh that changes only them reuses the template and pays only the warm stage.
