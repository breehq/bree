# 0022: Agents change their environment, and move into it

**Status:** Accepted, 2026-11-28. Amends 0016 (when builds run, what keys them) and 0019 (a task's workspace can change). Amended by 0026: a task starts from the newest ready build of its digest, and the default branch's snapshots are kept current. Evidence: a Claude Code session copied into a sandbox of another environment build resumed there over ACP v2 and answered from its earlier context.

## Context
- A task agent can edit its repository's `.bree/` like any file, but nothing let it find out whether the change works, or use it: its workspace stays what the task started from until the task ends.
- Builds were keyed by the repository's whole tree, so every commit built every environment again, and tasks waited on builds that changed nothing.
- A workspace can't change its own environment. Substrate forks only from tags of the same template, and each build is its own template. Moving means a new sandbox, and carrying over what the agent needs.
- ACP v2 resumes a session by id and working directory (`session/resume`), with the session's state held by the agent. It has no export or import, and `session/fork` (unstable) stays inside one agent process. What makes a session up on disk is the harness's own business:
  - Claude Code: the transcript `~/.claude/projects/<cwd>/<id>.jsonl`, the subagents' transcripts beside it, and `~/.claude/session-env/<id>`.
  - Codex: rollout files `~/.codex/sessions/YYYY/MM/DD/rollout-*-<id>.jsonl`. A thread missing from Codex's SQLite index is found by its file name and the index repaired. The working directory comes from the resume request.
- Every workspace's working directory is `/workspace`, so a session resumed in another sandbox finds the same path.

## Decision

### Environments are keyed by what they're built from
- **The builder computes an environment's digest** whenever it reads a source: the definition's text, the files its steps' and warm stage's `inputs` match (by path, mode and content), the agent layer, and the version of the build rules. Two commits with the same digest build the same image.
- **A build is reused by digest,** not by tree: a task on a commit that changed only code starts from the existing build.
- **A push builds what changed.** On a push to a branch of a connected repository, the core fetches it and builds each environment whose digest has no build yet, as Bree, so the tasks that start on it don't wait. A digest whose build failed isn't built again by a push, which would fail the same way: it's built again when its definition or contents change, when the organization's secrets change (it may have failed for want of one), or when someone asks.

### Task agents change their environment
Task agents get four tools:
- **`validate_environment`** checks the workspace's definitions as they are, with the builder's parser.
- **`build_environment`** builds one of them from the workspace as it is: every file git tracks, with uncommitted changes. The core copies them from the sandbox to the builder; nothing is committed or pushed. The tool returns at once with the build; the outcome reaches the agent as a message from the core, at the end or in the middle of its work.
- **`environment_info`** says what the workspace was built from, what the task's branch defines now and whether that's the same, and the builds the task asked for.
- **`move_to_environment`** moves the agent into a new sandbox of a ready build of the task's repository.

The core decides nothing about when to change. Agents decide; people ask them to (`bree tasks say <id> "move to the latest demo build"`).

**An agent that changed its environment moves into the new build and checks the change there.** What it checks is what it then works in. There's no separate trial sandbox: a move is already safe (below), and an environment that turns out worse is left by moving back to the build the agent came from.

### Moving
- **The move happens when the agent's run ends,** so the session is complete. Asking for it in the middle of a run only records it.
- **What moves:**
  - always, the git repository as it is: branches, unpushed commits, the latest stash, the index and every tracked file as it is in the working tree;
  - always, the harness's session: the runner exports and imports each harness's files (rule 7), and the new runner resumes the session by its id;
  - the paths the agent names: files git doesn't track or ignores, such as a scratch script or a downloaded fixture.
  Processes and memory don't move: the new sandbox starts from the build's warm snapshot, with its own services running.
- **Only the agent's own work travels.** The new sandbox fetches the repository's history from origin through the git gateway, which knows the sandbox the agent is moving into. The old one sends a git bundle of the commits origin lacks, one for the index and working tree among them, with the refs and config. If origin can't supply the rest (no remote, or a commit gone from it), the whole repository moves instead.
- **Archives stream from the old runner to the new one through the core,** which holds one chunk at a time. Runners never reach each other.
- **The switch happens once the new sandbox has resumed the session.** Until then, any failure leaves the agent where it was, told why.
- **Then the agent hears from the core** what it moved to, what came with it, and which services run, and carries on.
- **The old sandbox is kept, suspended, until the agent's first run in the new one ends.** If that run fails, the agent moves back to the old sandbox and is told why; otherwise the old sandbox is deleted.
- The agent's log continues: events from the new sandbox are numbered after the old one's.

### People and their own agents
- They change environments the way they always have: edit `.bree/`, `bree environments validate`, push, and `bree git repos build`, or let the push build it. A task started on the branch uses that build.
- A task already running keeps its environment until its agent moves. `bree tasks show` shows what the task was built from, and the core tells nobody to move.

## Consequences
- An agent can iterate on an environment without committing: validate, build, try, move, and keep its context.
- Builds from a workspace have no commit of their own. A task started later on the pushed commit reuses the build when the digests match.
- A move's cost follows the agent's own work, not the repository's size: history comes from origin, the rest streams through the core without being held there. Large untracked paths the agent carries still travel whole.
- Moving works across harnesses only in the sense that each harness carries its own sessions: a session can't move from Claude Code to Codex.
- **Open:**
  - Codex's move is verified from its source, not yet live (the dev organization has no OpenAI key).
  - Builds requested by a task don't survive a core restart. The agent learns of the failure only by asking (`environment_info`).
  - Throwaway and old sandboxes are deleted by the core that made them; one that a restart orphans stays until someone deletes it.
  - A changed install sandbox spec doesn't change a digest, so a build is reused across it.
  - Ignored files the agent forgets to carry are lost with the old sandbox, and so are reflogs, older stash entries and local tags.
  - Keeping the workspace on a Substrate volume, which survives a change of template, could replace copying altogether; see [deferred](../deferred.md).
