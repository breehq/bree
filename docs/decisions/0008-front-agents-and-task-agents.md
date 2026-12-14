# 0008: Front agents talk; task agents work in workspaces

**Status:** Accepted, 2026-11-23. Changes the session-to-sandbox mapping in the architecture doc. Amended by 0019 (continuing tasks) and 0020 (messages and runs replace turns; tasks can be started directly).

## Context
- One agent session is one sandbox, and it runs one turn at a time. A coding turn can run for tens of minutes. While it runs, a message in the same thread waits, and Bree goes quiet in Slack. That breaks its main promise: be responsive to humans.
- Coding work needs an application environment: the repository, dependencies, databases and a running app. That can be gigabytes of files and memory. The agent doing the work must operate on those files directly. Syncing files or round-tripping through git is not acceptable, and NFS is too slow for tests and servers.
- Measured (spike 0003), on gVisor: a 4 GB sandbox resumes on its own node in 0.12–0.23 s. On another node it resumes in about 8 s, because the snapshot downloads first. It suspends at about 5 s per GB. A small sandbox resumes fast anywhere.

## Decision
Bree runs two kinds of agent. Both run on the substrate behind ACP (0001, 0002).

- **Front agent.** One per conversation. It talks to the people in the thread, works out the intent, delegates work and reports progress. Its sandbox is small and has no workspace. It never reads or writes workspace files.
- **Task agent.** One per task. It does the work: code, tests, running the app. It acts on the files in its workspace directly.
- **Workspace.** The sandbox a task agent runs in. It holds the repository, the dependencies and the application environment. Its heavy state lives on node-local storage. It stays on its node, and before it suspends, it stops its app processes and drops its caches. The storage design is settled by the next benchmark (`reference/storage.md`).

Delegation goes through the core, in code:
- The front agent starts, steers, queries and cancels tasks through tool-gateway calls. Policy and audit apply to these like any other tool call.
- The core creates the workspace, records the task's intent, and runs each task turn as the principal who asked for it.
- The core relays the task's progress and results to the front agent as events. The front agent never calls a workspace itself.

Both people and the front agent can watch and steer a task:
- **People can drill in.** Anyone in the conversation's audience can open a task to see its live progress, and can steer the task agent directly. Their message goes to the task as a turn, or as steering of the current turn, and runs as them. They can do this through the API, the MCP and the web UI, and on the surface where they're working.
- **The front agent can too.** It steers a task through the tool gateway, on behalf of the person who asked it to. When someone asks, it follows the task's live progress. By default it gets only milestones and results, which keeps it cheap.
- **One task, one line of control.** Every steering message goes through the core's turn coordinator for that task, whoever sent it. The coordinator orders the messages and attributes each one to its principal. It tells the front agent when someone steered the task directly, so its account to the conversation stays accurate.

## Consequences
- Bree answers while work runs. The front agent's small snapshot keeps its resume sub-second, even on another node.
- A workspace's size and its slower cases (a resume on another node, suspend time) fall on the task, not on the conversation.
- There are two harness sessions per piece of work. That costs more tokens, and the handoff can lose context. So the core passes the conversation's relevant context and intent to the task explicitly, and evals cover the handoff.
- The turn coordinator runs one turn at a time per agent, not per conversation. It decides in code which agent a message is for.
- The runner and the core–runner protocol are the same for both agents. They differ in template, tools and policy.
- Task events are streamed to several watchers: people who drill in, the front agent and the audit log. The core fans them out. Watchers never connect to a workspace.
- Open: how many tasks a conversation can run at once; whether a front agent can be shared across conversations; and how drilling in looks on each surface (for example, a thread of its own in Slack).
