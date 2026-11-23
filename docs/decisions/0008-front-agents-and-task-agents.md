# 0008: Front agents talk; task agents work in workspaces

**Status:** Accepted, 2026-11-23. Changes the session-to-actor mapping in the architecture doc.

## Context
- One agent session is one actor, and it runs one turn at a time. A coding turn can run for tens of minutes. While it runs, a message in the same thread waits, and Bree goes quiet in Slack. That breaks her main promise: be responsive to humans.
- Coding work needs an application environment: the repository, dependencies, databases and a running app. That can be gigabytes of files and memory. The agent doing the work must operate on those files directly. Syncing files or round-tripping through git is not acceptable, and NFS is too slow for tests and servers.
- Measured (spike 0003), on gVisor: a 4 GB sandbox resumes on its own node in 0.12–0.23 s. On another node it resumes in about 8 s, because the snapshot downloads first. It suspends at about 5 s per GB. A small sandbox resumes fast anywhere.

## Decision
Bree runs two kinds of agent. Both run on the substrate behind ACP (0001, 0002).

- **Front agent.** One per conversation. It talks to the people in the thread, works out the intent, delegates work and reports progress. Its actor is small and has no workspace. It never reads or writes workspace files.
- **Task agent.** One per task. It does the work: code, tests, running the app. It acts on the files in its workspace directly.
- **Workspace.** The actor a task agent runs in. It holds the repository, the dependencies and the application environment. Its heavy state lives on node-local storage. It stays on its node, and before it suspends, it stops its app processes and drops its caches. The storage design is settled by the next benchmark (`reference/storage.md`).

Delegation goes through the core, in code:
- The front agent starts, steers, queries and cancels tasks through tool-gateway calls. Policy and audit apply to these like any other tool call.
- The core creates the workspace, records the task's intent, and runs each task turn as the principal who asked for it.
- The core relays the task's progress and results to the front agent as events. The front agent never calls a workspace itself.

## Consequences
- Bree answers while work runs. The front agent's small snapshot keeps its resume sub-second, even on another node.
- A workspace's size and its slower cases (a resume on another node, suspend time) fall on the task, not on the conversation.
- There are two harness sessions per piece of work. That costs more tokens, and the handoff can lose context. So the core passes the conversation's relevant context and intent to the task explicitly, and evals cover the handoff.
- The turn coordinator runs one turn at a time per agent, not per conversation. It decides in code which agent a message is for.
- The runner and the core–runner protocol are the same for both agents. They differ in template, tools and policy.
- Open: whether people can talk to a task agent directly (for example, to pair on a task); how many tasks a conversation can run at once; and whether a front agent can be shared across conversations.
