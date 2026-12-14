# 0034: Workflow instances expire when idle, and extensions have ceilings

**Status:** Proposed, 2026-12-15. Amends 0030 (workflow instances). Builds on 0028 (coordinators) and 0032 (task expiry).

## Context
- A workflow instance ends only when its handler returns `done`. Done instances are deleted 30 days later, but one that never finishes keeps its row and its state (up to 256 KiB) forever.
- Handlers forget to finish. A pull request workflow that waits for reviews may never hear that the pull request was closed, because it never subscribed to `closed`. A key template over a busy event creates instances nobody will ever wake again.
- Nothing bounds how many instances an extension holds, or how much state. A bug in a key template can create thousands in an hour, and an owner has no way to see it or clean up after it.
- The core runs as two or more nodes (0028), so whatever ends instances must act once, whichever node runs it.

## Decision

### Idle workflow instances expire
- **Idle** means nothing can wake the workflow instance: no pending delivery, no wait, no timer (a schedule's included), no live lease, and it isn't parked. An instance is idle from its last delivery, or from an owner unparking it.
- **Its period** is its type's own, when the extension declares one (`idle_expiry_days` in the manifest, 1 to 365; `idleExpiry: "90d"` in the SDK), or else the organization's default, `idle_expiry_days` in the extension settings: 30 unless an owner changes it (1 to 365). A declared period may be longer than the default. It's shown to owners for approval in the core's words, beside the permissions ("keeps idle pull_request workflow instances for 90 days"), so declaring or changing one needs an owner's approval like a new permission.
- **One final delivery.** Once idle for its period, the instance gets a delivery of kind `idle`, with the event `workflow_instance.idle` (`idle_since`, `idle_days`). Its handler can keep the instance by setting a wait or a timer, or say a last word (post a summary, record its outcome). If the result leaves no wait and no timer, and nothing else was queued meanwhile, the instance is done, with any state the handler returned. A failed idle delivery is retried and parks like any other: a parked instance is never idle. A worker with no idle handler answers with an empty result.
- **Once, on any node.** The sweep runs every minute as part of the extensions' Oban sweep, which runs on one node at a time. For each idle candidate past its period, it locks the instance's row, decides again from a fresh snapshot, and queues the delivery with a dedupe of the instance's last delivery time, so two sweeps can't queue it twice and a later idle period gets a new one. Leasing and applying a result take the same row lock. An event routed to the instance at the same moment is queued behind the idle delivery and keeps the instance alive.
- **Audited and logged:** `extension.workflow_instance_expired`, attributed to the organization's Bree principal; settings changes as `extension.settings_changed` to the owner. Both reach the activity feed.

### Ceilings per extension
- **Two ceilings**, on live (not done) workflow instances: how many, 10,000 by default, and how much state in all, 100 MB by default. Each instance records its state's size when it's written, so the totals are a sum over the extension's rows.
- **One home: the extension.** Owners set them per extension (`bree extensions limits`, `PATCH /extensions/<name>/limits`); unset means the default. There is no organization-wide ceiling, so nothing needs a precedence rule.
- **At 80% of either, owners are warned;** at 100%, the warning says new instances are refused. Each crossing is told once: the extension's level (`ok`, `warning`, `reached`) moves by compare-and-set, and only the transaction that moves it records `extension.limit_warning` or `extension.limit_reached`, logs it and publishes it to the activity feed. The level is checked every minute, and at once when an instance is refused. Falling back under a threshold resets it silently, so the next crossing is told again.
- **At 100%, new workflow instances are refused.** A starter that would create one is dropped with a warning log naming the extension, type and key; `workflow_instances.emit` with `create: true` answers `limited` with the reason. Existing instances keep working, and a schedule's own instance is created regardless, since there is one per schedule. Concurrent creations can overshoot a ceiling by a few.

### Owners can see and prune
- **`bree extensions show`** (and `GET /extensions/<name>`, `list_extensions` in the platform MCP) shows each extension's instances by status, the state its live ones hold, the largest instance, the one idle longest, its ceilings and level, and each type's idle period with where it comes from. The activity page's Extensions view shows the same.
- **`bree extensions prune <extension> --idle-over <duration>`** (`POST /extensions/<name>/prune`, owners, at least an hour) marks every idle instance idle longer than that done, without a final delivery, as an owner's decision. Each batch is audited as `extension.workflow_instances_pruned` with the instances it ended. Like unparking, it isn't offered through MCP.

### The SDK helps handlers finish
- `@breehq/github`'s `endOnClose("pull_request" | "issues")` is a continuation on `closed` that ends the instance, with an optional last word first. The extensions template uses it, and the docs tell authors to end what they start.

## Consequences
- Storage for workflow instances is bounded by the instances in use, give or take the periods, and per extension by its ceilings.
- An instance whose handler forgot to finish ends a period after it was last woken; a handler that wants to live longer says so in its manifest, which an owner approves, or keeps a timer.
- A refused starter drops its event for that extension. The extension sees nothing until its owner acts; the event stays in the stream for 72 hours like any other.
- **Open:**
  - Done instances are kept 30 days regardless of the ceilings; the totals count only live instances.
  - Organization-wide ceilings across extensions, if one organization's extensions together grow too large.
