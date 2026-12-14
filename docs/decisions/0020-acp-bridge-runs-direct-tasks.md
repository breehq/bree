# 0020: The runner bridges ACP v2; messages, runs and tasks started directly

**Status:** Accepted, 2026-11-27. Amends 0002 (ACP version), 0008 (turns and steering) and 0019 (who starts tasks).

## Context
- The core–runner protocol had an endpoint per ACP feature: start a session, prompt, cancel, answer a permission request. Everything else in ACP (config options, commands, background work, mid-run prompts) was out of reach until wired through the runner, the core's runner client and the agent server.
- The core ran one turn per agent at a time and queued the rest. A message to a busy agent waited until its turn ended, so nobody could steer work in progress, and cancelling was the only way to stop a task heading the wrong way.
- ACP v2 (Preview since 2026-11-20) accepts `session/prompt` at any time: the agent inserts it into the work in progress or holds it, and reports its foreground state with `state_update` (`running`, `requires_action`, `idle` with a `stopReason`). Prompts carry an `idempotencyKey`. Both adapters serve it, and both steer the running work with a prompt sent mid-run (Claude at once, Codex through `turn/steer`).
- Only the front agent could start a task. Someone working with their own agent, through the CLI, had to go through a conversation they didn't need.

## Decision

### The runner is a generic ACP bridge
- **The runner speaks ACP v2 to the harness** and nothing ACP-specific to the core, beyond owning the session's lifecycle.
- **Out:** the core sends any JSON-RPC message for the harness to one endpoint: requests (`session/prompt`, `session/set_config_option`, `tool_call/cancel`, …), notifications (`session/cancel`) and answers to the harness's requests. The runner forwards them unchanged.
- **In:** everything on the wire goes into the runner's log, in order: what the harness sends (updates, requests, answers to the core's requests) and what the core sent. Answers come back through the log, not the HTTP response: a prompt's answer can wait minutes for insertion, and a suspend breaks connections.
- **The runner keeps only what ACP can't do:** the durable log and its cursor, the session's configuration, starting the harness and `session/resume` after a cold boot, a deadline on requests the core doesn't answer (answered with an error, which fails closed), commit identities, services and `exec`.
- A new ACP feature needs no runner change. The core adds code only where it decides something (permissions) or shows something.
- We track ACP v2 through its Preview and adjust as it changes.

### Messages and runs replace turns
- **A message is sent to the agent when it arrives,** as `session/prompt` keyed by the message's id, whatever the agent is doing. The agent decides whether it steers the work in progress or waits for the next round.
- **A run** is the agent's foreground work from leaving `idle` until it reports `idle` again. A message joins the run open when it's inserted, or opens one.
- **When a run ends, everyone waiting hears about it:** each conversation with a message in the run gets the outcome. For a task, if nobody in the run came from a conversation, the task's origin conversation gets it, and the relay says who steered it directly.
- **The agent acts for the sender of the latest message it took in.** Tool calls, pushes and commits are attributed to that person. Steering a task makes you the person it acts for, from that message on.
- **Stopping and cancelling:** stopping a task sends `session/cancel`: the work in progress ends, messages not yet taken in are dropped, and the task stays open for more messages. Cancelling also closes the task.

### Tasks can be started directly
- **Starting a task is the core's, not the front agent's.** The API, the CLI (`bree tasks start`) and the front agent's `start_task` call the same function, with the same checks and the same advice about tasks already working on the branch.
- **A task agent has no conversation of its own.** A task may have an origin conversation, the one that started it; a task started directly has none.
- **People steer any task they can see,** directly or through a front agent. A person's own agent, using their CLI, acts as that person: it is that person to Bree, with their permissions and their attribution.
- People and their agents follow a task through its events and its result (`bree tasks watch`, `bree tasks show`); nothing is pushed to them.
- **A user-facing MCP server**, offering the same task functions to people's own agents, comes later. The CLI is the interface until then.

## Consequences
- The core–runner protocol becomes v1. Sandboxes on the v0 runner can't be resumed by the new core; dev data from before this change is dropped.
- The front agent is steered by mid-run messages too: a second message to a busy front agent reaches it now instead of queuing.
- Every ACP message is in the log and stored by the core, so a transcript of the whole session can be rebuilt from the core alone.
- Harness parity (rule 7) depends on both adapters keeping their v2 behavior. The conformance suite should cover steering.
- **Open:**
  - A prompt taken in after the agent reported `idle` for the work it answered would open a run that never ends. Adapters send the answer at insertion, before the work, so this doesn't happen today; a run open without activity for long should still be closed.
  - Whether steering should be able to hold a message for the next round instead of steering (Codex has `idleBehavior`; ACP leaves it to the agent).
  - The user-facing MCP server, and narrower tokens for a person's own agent.
