# 0035: One approval mechanism

**Status:** Accepted, 2026-12-15. Builds on 0018 (tool-call policy asks), 0030 (owners approve extension versions) and 0033 (agents ask for network access).

## Context
- Three things already waited on a person, each its own way: an agent's network request (its own table, Slack DMs that were never edited after a decision, `bree network requests`), an extension version (its status on the version, Slack messages edited once decided, `bree extensions approve`), and now tool calls a policy rule says to ask about.
- People shouldn't learn three ways to say yes. A future page for a Bree session, linked from a GitHub or Linear conversation, should list and decide everything that session waits on.
- Who may decide differs: owners for extensions; owners, or the person the agent acts for within the member ceiling, for network access; the person the agent acts for, or owners when a rule says so, for tool calls.

## Decision
- **An approval** (`Bree.Approvals`) is one record of something a person is asked to decide: its kind (`tool_call`, `network_access`, `extension_version`), what's asked (a title, a summary and the kind's details), the context (the agent's kind, repository, environment, surface, task and its recent activity as the core recorded it), whose work it is (`agent_id`, `task_id`, `conversation_id`, the stable references a session's page will list by), the person it's for, who may decide, its expiry, its status (`pending`, then `approved`, `declined`, `expired`, `ended`, and for extensions `superseded` or `merged_live`), the option it was approved with, who decided and when.
- **Each kind decides** who may choose which option and what deciding does (`Bree.Approvals.Kind`). Network and extension rules keep their deciders; tool calls follow 0018.
- **The rest is one mechanism:** deciding locks the approval so exactly one decision counts; one Slack prompt (a direct message to each person who may decide and linked Slack, with a button per option they may choose and Decline; agents' and people's words escaped); every message that asked is edited to show the outcome once it's closed; one API (`GET /approvals`, `GET /approvals/:id`, `POST /approvals/:id/approve|decline`) and CLI (`bree approvals list|show|approve|decline`); one sweep that expires what nobody decided; ending a task ends its pending approvals. A click counts as the Slack user who clicked, mapped to their principal under the same rules as the API. Only people decide; deciding needs a person's token with the write scope, and what only owners decide (extension versions, additions to the network baseline) the setup scope too.
- **Existing data moves, typed details stay.** A network request becomes an approval with the same id; its hosts, ports, mode, reason and the baseline rule it added stay in `network_requests` as the approval's details, and its status, scope, deciders and expiry move to the approval. An extension version keeps its status, which is the version's lifecycle (it goes on to be active or superseded); the approval is the ask, and the Slack messages that asked move from `extension_approval_messages` to the approval's messages. The migration copies every row. The older endpoints (`/network/requests`, `/extension-versions/:id/approve|decline`) remain and go through the same mechanism.
- **Waiting.** A tool call blocks until its approval closes or expires, hearing the decision at once on the node it waits on and checking the database every few seconds in case the broadcast didn't reach it.

## Consequences
- One place lists what a person, a task or a conversation waits on, and every surface decides the same way. The session page needs only a view over `/approvals?conversation=` or `?task=`.
- Network requests' Slack messages now show their outcome too.
- The approval table is a ledger of asks, not of everything a kind knows: a kind with state of its own keeps it in its own table.
- **Open:** approval in the conversation where the work was asked for, not only in DMs; a web page per session; per-organization expiry and limits.
