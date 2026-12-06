# 0028: Coordinators have owners in Postgres, and their effects are fenced

**Status:** Proposed, 2026-12-05. Amends 0020 (one coordinator per agent) and 0024 (one writer per Slack thread) to hold across nodes.

## Context
- **The core coordinates through long-lived processes:** one per agent, one per Slack thread, one per build and warm stage. Each must be the only one of its kind, because it sends messages to a harness, posts to Slack or drives a build, and a second one would do it again.
- **Today they're single only because there is one node.** They're found through node-local registries, and sweepers start one wherever none is running locally. A second node, including the overlap of a rolling deploy, would start duplicates. Until this decision is built, an advisory lock keeps the core on one node (`Bree.SingleNode`).
- **No ownership scheme can promise exactly one owner.** A process that pauses (a long GC, a stalled VM, a partition) wakes still believing it owns what it owned. Distributed registries such as `:global`, Horde and Syn resolve a duplicate after the fact, by killing a process that has already acted, and none of them hands out a fencing token. Leases have the same flaw unless whatever the owner changes checks a token.
- **The work is already rows.** Queued messages, received Slack messages and builds in progress live in Postgres, and the runner's log is durable, numbered and read by cursor. A coordinator can always rebuild itself from them.
- **Deploys must not disrupt agents.** An agent works in its sandbox, but it needs the core for credentials, tools and git on every request, and its coordinator for steering, permission answers and the stream people watch.

## Decision

### Ownership
- **Each core node has an incarnation:** a row in `core_instances` with a fresh id at every boot, heartbeated every 5 seconds over a connection of its own, so a busy pool can't starve it. It's live while its heartbeat is under 15 seconds old by the database's clock.
  - A node that hasn't managed a heartbeat for 10 seconds by its own clock, or that finds its heartbeat lapsed, stops everything it owns, and starts again as a new incarnation once the database answers. An incarnation that lapsed never comes back: acquiring a claim, and every fenced write, require the instance's own heartbeat to be current, so a node that wakes from a stall can do neither in the moment before it notices.
  - Only what the instance owns stops with it. The HTTP listeners, the webhook listener and the job runner are beside it: a node that can't reach Postgres answers 503, to be sent again, and serves as soon as the database is back. Before a node's first contact with the database, it answers 503 to everything and isn't ready: it hasn't yet seen Postgres enforce organization isolation ([ADR 0009](0009-organizations-are-tenants.md)).
  - Each heartbeat reads when the server that answered it started. When that changes, Postgres failed over or restarted, and what the node's coordinators remember may be ahead of the database. The instance ends, so they start again from the database, and first moves the epoch sequence a million ahead.
- **Each coordinator has a claim:** a row in `coordinator_claims`, keyed by kind and entity (`agent`, `slack_thread`, `build`, `warm`), holding its owner's instance and an **epoch** from one database sequence. Acquiring a claim, taking one over from an instance that isn't live, and handing one to another node are single conditional statements, and each takes a new epoch.
  - A claim that's given up keeps its row and its epoch, with no instance. The latest epoch of an agent is needed by whoever talks to its sandbox, owner or not (below).
  - Within a node, a coordinator is one process by a local registry; the claim decides between nodes. A process that stops without giving its claims up has them released for it.
- **Placement is first come:** whichever node first needs a coordinator tries to claim it, and the database picks the winner. Sweepers start coordinators for work with no live claim.

### Fencing, where each effect lands
- **Postgres:** every transaction in which a process that holds a claim writes first checks the claim `FOR SHARE`. The core's database layer does this for the process, so no write can forget to. A takeover waits for such a transaction, so a stale owner's transaction commits before the takeover or fails. Each event's effects, and the cursor that says it was handled, commit together. Constraints back this up: one running run per agent, idempotency keys on messages the core writes, status changes as compare-and-set.
- **The runner:** the core puts the epoch in the token it already signs for each request. The runner keeps the highest epoch it has seen and refuses lower ones, and once it has seen one, refuses requests without. So every request to an agent's sandbox carries the agent's latest epoch, including those made on the agent's behalf by a process that isn't its owner, such as a tool call that reads its workspace. A runner too old to know about epochs gets the idempotency it has today.
  - The runner's refusal carries the highest epoch it has seen. An owner refused while the database still says the claim is its own has found epochs going backwards, as after a failover that lost commits: it moves the sequence past that epoch, takes a new one for the claim, and goes on. It's logged as an error.
- **Slack**, which can't check anything: a post is claimed as a `slack_posts` row before it's sent and recorded once Slack answers. A claimed post with no answer is given up, not posted again: Slack may have it, and a missing post is better than a second one ([ADR 0024](0024-slack.md)). A streaming reply's message and length are recorded as they grow, so a new owner continues the same message.
- **Substrate**, which can't check anything either: a sandbox a coordinator creates for itself carries its epoch in its name. A build's warm sandbox is also recorded on the build, so the build's next owner can carry its warm command on in it; a run takes the name off the build before it deletes the sandbox, which a run that has lost the build can't do. Suspending or deleting an agent's sandbox is preceded by a claim check.

### Distributed Erlang, for speed only
- Core nodes form a cluster: `dns_cluster` over a headless Service, a fixed distribution port, a NetworkPolicy admitting only core pods, and TLS distribution by default, because the core holds every credential.
- **PubSub messages are hints:** ids and plain data, never structs. Every subscriber can catch up from the database by cursor, and re-checks on a timer, so a lost message costs latency, not correctness. That holds for owners too: a node tells its own agents' servers to look for work every 10 seconds, and a Slack thread's server looks for what has waited every 30.
- **Two things are asked of an owner's node directly,** and fail with an error when it can't be reached: stopping an agent's work in progress, and stopping a build's run.
- **Handoff:** a draining node passes each agent's and Slack thread's coordinator to a successor: a live instance that isn't draining, the newest version first, passing over any that doesn't answer.
  - The coordinator stops at a known point and offers its state as a versioned map. The successor starts it in standby with that state.
  - Moving the claim in Postgres is the commit point. The successor is then told to carry on, and carries on by itself if it's never told and finds the claim is its own; one that's never given the claim stops.
  - The successor may refuse the map and start cold from the database, which is always correct.
  - Measured with two nodes on one machine: 20 to 30 milliseconds from the old coordinator stopping to the new one carrying on.
- **What isn't handed over is resumed.** Setting a sandbox up and moving into another run beside the agent's coordinator, and are made again from the start by whoever owns the agent next. A build's run is stopped and its claim given up: the builder goes on with the build, and a warm command goes on in its sandbox where the runner keeps keyed execs.
- No `:global`, Horde or Syn for ownership. If distribution fails, Bree gets slower, not wrong.

### Jobs
- Work that's a job, not a conversation, runs on **Oban** (open source), enqueued in the transaction that records its trigger: webhook deliveries, Slack interactions, relays, build reports, provisioning and sweeps.

### Deploys
- At least two core replicas, rolling with `maxUnavailable: 0`, a disruption budget, and a long grace period for the few operations that can't move.
- On SIGTERM a node marks itself draining, stops being ready, waits for traffic to move, hands off its coordinators, ends long-polls so clients reconnect elsewhere by cursor, lets Oban finish, releases what's left, and stops.
- Migrations run once before a rollout and are expand-then-contract, because two versions share the database during it.
- Hot code upgrades aren't used. Handoff is needed anyway for node drains and failures, and unlike a relup it can always fall back to a cold start.

## Consequences
- The core can run on several nodes and deploy without stopping coordinators. A planned move costs a coordinator one database round trip. A node that dies without warning costs its coordinators up to 15 seconds of inattention; agents keep working throughout.
- Correctness never depends on the cluster. Postgres arbitrates ownership and the resources check epochs. The cost is a claim check in every effect transaction and one heartbeat per node.
- Two coordinators can coexist briefly, and when they do, the stale one's effects are refused or harmless. Slack and Substrate can't refuse, so a duplicate post or suspend needs a stale owner to pause inside a few milliseconds of code. A suspend done by mistake heals itself when the sandbox is next woken.
- The runner protocol gains an optional epoch claim, a keyed `exec`, and a log event for SIGTERM.
- Coordinator callbacks must not block for long. Provisioning, checkout, moves and warm stages become resumable steps.
- Claims, instances and jobs live in each cell's Postgres, and no distribution crosses a cell, so stage 3 needs nothing new.
- **Built:** instances, claims, fencing in Postgres and at the runner, clustering, jobs, draining and handoff. What the pod must be given is in bree-core's `docs/deploying.md`. Distribution over TLS is tested: two release nodes cluster over it and refuse a certificate from another CA or none, and the two-node drain test runs over it (`bin/test-dist-tls`).
- **A sandbox being evicted** is suspended synchronously, on the runner's log entry for the signal: at once when its agent has nothing in flight; otherwise when the run ends, the agent starts a tool call, or 90 seconds have passed, whichever is first. It's then woken at once, on another worker. Waiting for the run to end could outlast Substrate's 30 minutes and lose the workspace; suspending mid-call costs at worst one repeated model request. The time of the signal is on the agent, so a new owner goes on counting. A sandbox that crashed all the same is reverted to its last snapshot, its run fails saying so, and the agent is told what it no longer has.
- **Synchronous replication to whatever Postgres fails over to is required in production.** The core keeps its own machinery safe without it (above), and logs an error at every start when the server streams to replicas and none is synchronous. It can't recover what a failover drops: a revocation, an accepted message, a recorded Slack post, audit events.
- **Open:**
  - A short cache of credential decisions, so a Postgres failover doesn't deny model calls. It bends "fail closed", and isn't built: how the harnesses retry a refused model call is measured first.
  - Two measurements behind the eviction wait: whether both harnesses recover a model call cut by a suspend and a memory restore, and how long a synchronous suspend of a real workspace takes. If they recover, the wait can go.
  - Whether Substrate's suspend and delete calls accept a precondition that could carry a fence.
  - When the runner's epoch becomes mandatory, which depends on how long old snapshots may live.
