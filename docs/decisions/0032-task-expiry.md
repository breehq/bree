# 0032: Tasks expire

**Status:** Proposed, 2026-12-14. Amends 0019 (continuing tasks) and 0030 (`task.ended`). Builds on 0028 (coordinators).

## Context
- A task never ends unless someone cancels it. Its agent's sandbox is suspended about 30 seconds after it goes idle, so it uses no CPU or memory, but its snapshot, its row and its history are kept forever. Snapshots are the expensive part: each holds the workspace's disk and memory.
- Extensions start a fresh task by default (`tasks.start` with `new`), so tasks pile up faster than people would start them.
- Most tasks are finished long before anyone cancels them. Work on a pull request is done once it's merged or closed. A task nobody has touched for two weeks is very unlikely to be continued, and continuing it would mean working from a two-week-old checkout anyway.
- 0019 left open what to do with a task whose snapshot is gone: re-creating it from its branch keeps the pushed work but loses the session.
- The core runs as two or more nodes (0028), so whatever ends tasks must act once, whichever node runs it.

## Decision

### When a task expires
- **Its pull request was merged or closed a day ago.** A task records when its pull request closed. The GitHub `pull_request` webhook (`closed`, `reopened`) enqueues a job that reads the pull request's current state through the provider, since deliveries can arrive out of order, and records the time it closed on the repository's open tasks for that number, or clears it when it's open again. The day counts from the later of the close and the task's last activity, so a person who messages the task after the merge gets a day too.
- **Nothing happened in it for 14 days.** A task's last activity moves when it starts, takes a message, or its status changes (a run ends, for instance).
- **Never while it works.** Only an `idle` or `failed` task expires, and only when its agent has no message in flight and no run open. A task that's working when its period passes expires once the run ends and the period has still passed. Cancelled tasks don't expire: they're closed already.
- **Both periods are organization settings**, defaults when unset: `pull_request_closed_hours` (24) and `inactive_hours` (336). Owners change them with `bree tasks settings set` or `PATCH /task-settings`; anyone can read them. They aren't offered to agents through MCP: an agent acting for a person shouldn't change an organization's retention.

### What expiring does
- **The task's status becomes `expired`, which is final, like `cancelled`.** It records when and why (`pull_request_closed` or `inactive`). Its row, its conversation and messages, its agent's events and its audit trail stay, so it can still be listed, shown and followed.
- **Its sandbox is deleted,** with its snapshots. The agent's status becomes `deleted`, and a message that reaches it anyway fails with that reason. Sandboxes of cancelled tasks are deleted the same way, once their agent is quiet.
- **It can't continue.** A message to it, from a person, a front agent or an extension, is refused with what happened and how to carry on: a new task on the same branch. The front agent is told to offer that to the person, with instructions that carry over the expired task's latest result, since the new agent starts without its session. `start_task` no longer offers expired tasks as candidates to continue. This answers 0019's open question: a task whose sandbox is gone isn't re-created; a new task on its branch picks up the pushed work.
- **`task.ended` is emitted with `status: "expired"`** and a `reason`, for everyone granted the repository and directly to the workflow instance that started the task. `task.ended` is still emitted each time a task's work stops; `expired` and `cancelled` are its final ones.
- **Everything is audited and logged:** `task.expired` and `agent.sandbox_deleted`, attributed to the organization's Bree principal, `task.settings_changed` to the owner. The activity feed shows the status change, with its reason.

### Once, on any node
- The task sweep is an Oban job, one at a time across the cluster, every minute. For each organization with tasks due, it expires each task in a transaction that locks the task's row and decides again. Messaging a task takes the same lock, so a message and an expiry never cross: one of them sees the other.
- The deletion is a job of its own, unique per agent, enqueued in the transaction that expires the task. It deletes only while holding the agent's claim (0028): if a coordinator holds it on any live node, or runs on this one, it waits for the next sweep. The sweep enqueues it again for every ended task whose sandbox is still there, so a failed or skipped deletion is retried.

## Consequences
- Storage for snapshots is bounded by the tasks in use, give or take the periods.
- A person who comes back to a task after the period finds it expired and starts a new one; work that was pushed carries over, the session doesn't. Unpushed work in an expired task's workspace is lost with its sandbox.
- Tasks whose pull request was opened outside Bree, or from another task, expire only by inactivity: the close is recorded only on tasks that have the pull request.
- **Open:**
  - Front agents and other sandboxes not owned by tasks (old conversations' front agents, warm tags, templates) are still never collected.
  - An organization can lengthen the periods up to a year but can't turn expiry off.
