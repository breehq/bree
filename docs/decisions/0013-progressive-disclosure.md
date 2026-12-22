# 0013: Bree discovers what it can do, as it needs it

**Status:** Accepted, 2026-11-26. Amended 2026-12-14: the catalog, `bree_help` and harness tool search, as built; skills over MCP removed. Amended 2026-12-15: the instructions and the catalog name the organization's MCP servers. Amendment proposed 2026-12-22: front agents with a profile ([0040](0040-agent-profiles.md)).

## Context
- Two failures pull in opposite directions:
  - **It claims it can't.** Bree tells someone it can't do something we built it to do.
  - **We overload its prompt.** We avoid the first failure by putting every capability, procedure and system detail into its prompt at session start. That costs tokens on every turn, dilutes attention, and gets worse with each feature.
- What Bree can do also depends on context: which organization, which connections it has, the person asking, the conversation's intent, and whether it's a front agent or a task agent (ADR 0008). A static prompt can't say what's true for this turn.
- The harnesses already disclose things progressively. A skill shows only its name and description until it's used, MCP tools carry their own descriptions, and Claude Code defers MCP tools: only names and the server's instructions load at the start, and the model searches for the rest.

## Decision
**Bree's self-knowledge is layered. Each layer is small, and points to the next.**

1. **The prompt is a map, not a manual.** Session instructions carry only who Bree is, its standing rules, what kind of agent it is, and where to look next. A test holds each kind's prompt to a token budget. A capability doesn't earn space there; a pointer to it might. A front agent with a profile ([0040](0040-agent-profiles.md)) has a budget of 1,500 tokens instead of 720, checked when the profile is published: a role takes more words than a map.
2. **Tools describe themselves.** The core's MCP tools are the main surface. Each one's name and description say what it does and when to use it. An agent sees only the tools that apply to it: those offered to its kind, whose requirements its organization has met (a tool's catalog entry names them, below), and that its policy allows.
3. **One capability catalog, generated from code.** Every capability has a short entry: what it does, when to use it, what it needs, and how to set that up.
   - **Tools give their own entries.** `Bree.Tools.Tool.catalog/0` is a required callback: the section, when to use it, keywords, what it needs (`Bree.Catalog.Requirement`: a Slack workspace, a git connection, a repository, network requests turned on), whether it loads upfront, and the CLI commands and API routes people use for the same thing. What it does is its description, so the two can't drift. A requirement gates the tool: it's offered only once the requirement is met, so the tool list and the catalog never disagree.
   - **What people do through the CLI and the API** that no tool does is a short hand-written list (`Bree.Catalog.Capabilities`). A test fails when an API route appears in no entry, or an entry names a route that doesn't exist. Another fails when a tool module isn't registered.
   - **Procedures** (below) are entries too, with their steps.
   - **The organization's MCP servers** (ADR 0018) are entries too, one per server, made when they're read (`Bree.Catalog.entries_for/1`): what it's for is the owner's description, and its name and its tools' names are keywords, so "can you do this in Linear?" finds it. Its status is the caller's: available, with its tools' names; needs setup when it acts as each person and the person the agent works for hasn't linked (`bree mcp link <server>`); not available when the tool policy denies all its tools or nobody is directing the agent's work; or for another kind of agent.
   - It is the source for `GET /api/v0/catalog`, `bree help --json [question]` (and `bree help "<question>"` for people), and `bree_help`.
4. **`bree_help` answers questions from the catalog.** Every kind of agent has it. It takes a question ("can I open a pull request?", "how do I watch a task?") and returns only the matching entries, each marked for the caller: **available** now; **needs setup**, with what's missing and the command an owner runs; **for another kind of agent**, with how to get it done (a front agent starts a task; a task agent says so in its summary); or **done by people**, with the `bree` command. Search is exact names first, then a section's name returns the section, then keywords with light stemming over titles, descriptions and each entry's keywords. No embeddings and no model in the core (rule 1). A question that matches nothing gets the index of sections.
5. **Procedures are written as skills.** Multi-step know-how lives in the core, one directory each under `priv/skills/<name>/` (`SKILL.md` and supporting files): writing an extension (its reference is the extension guide), changing an environment definition, requesting network access. Agents get them through `bree_help`, as `procedure` entries with their steps. A supporting file an agent needs has a tool of its own, such as `extension_guide`. A profile brings procedures of its own ([0040](0040-agent-profiles.md)), kept with its version and read the same way, by that profile's agents alone.
6. **The core leaves breadcrumbs in the moment.** When a turn's context makes something relevant, the core adds a one-line hint to the turn's framing, chosen in code. For example: a person mentions a pull request, and the organization has no GitHub connection; or a task finished, and its result is waiting. The hint names the tool or skill to use. It isn't a rule: rules stay in code (rule 3). Not built yet.

**Bree checks before it says no.** Every kind of agent's session instructions say: before telling anyone it can't do something, or when unsure how, ask `bree_help`. If it's possible but missing something, it says what's missing and how to get it, rather than refusing.

**An agent that doesn't delegate hears only what it can use** ([0040](0040-agent-profiles.md)). Its tools, the server's instructions and `bree_help` leave out repositories, tasks and `bree` commands, and it tells people whom to ask rather than what to run.

### Harness tool search
We rely on the harnesses' own deferred MCP tool loading; we don't build dynamic tool calling of our own. The core helps it find the right tools:
- **Server instructions.** `initialize` returns `instructions` generated from the catalog: the sections the caller's tools cover, the words to search with, and to ask `bree_help` before saying no.
- **The instructions name the MCP servers the caller gets tools from**, one line each: `- <server>: <description>`, or its tool prefix when it has no description. A server is named when at least one of its tools is in the caller's list, so its kinds and the tool policy apply. A server that acts as each person is named for its kinds even when the caller can't list its tools yet, because the person the agent works for hasn't linked or none are known, with a note saying who runs `bree mcp link <server>`; it's left out only when the policy denies every tool known for it, from anyone's list. Proxied tools load by search like the rest, and an agent can't search for a server it doesn't know about. The description is the owner's, set with `bree mcp add --description`; text a server sends about itself (its `instructions` or `serverInfo`) is third-party input and never reaches Bree's instructions. The list stops at 20 servers or 1,600 characters, whichever comes first, and says how many more there are, so the instructions stay well under Claude Code's 4,096-character cut; a test holds them under it with 25 servers.
- **A few tools load upfront**, marked in `tools/list` with `"_meta": {"anthropic/alwaysLoad": true}` from their catalog entry:
  - `bree_help`, so checking before saying no costs no search;
  - `whoami`;
  - front agents: `start_task`, `message_task` and `list_tasks`. Delegating and continuing work is almost every turn of a front agent, which is expected to answer quickly; a search before each would add a round trip to most turns;
  - task agents: `open_pull_request`, how almost every task ends;
  - short-lived agents: `respond`, the only way they finish.
  Everything else is found by search. The instructions and the upfront tools have a token budget per kind of agent, held by a test.
- **Descriptions start with the words an agent would search for** ("Task status: …", "Network policy: …"). Tool names don't change yet: prefixing them by section (`task_status` → `tasks_status`, and so on) is a follow-up, to make after the MCP proxy lands so the two don't conflict.

### Skills over MCP: not served
Claude Code can load skills from an MCP server (the `io.modelcontextprotocol/skills` extension, SEP-2640). The core doesn't serve them. Claude Code discovers them only over MCP 2026-07-28, behind a feature flag that's off by default and plan checks that API-key sessions, which Bree's sandboxes are, don't pass. No other harness Bree runs loads skills from a server, so serving them would be an exception to rule 7 for no gain: `bree_help` already gives every harness the same procedures. Writing procedures as `SKILL.md` keeps the option open. We'd reconsider when Claude Code loads skills over MCP for API-key sessions by default, when another harness Bree runs supports it, or when the core moves to MCP 2026-07-28 for other reasons.

### What we verified on the stack
Read from the pinned sources (Claude Code 2.1.332, `@agentclientprotocol/claude-agent-acp` 0.113.0 with its Agent SDK, `codex-acp` 2.12.1) and the policy the core writes, not yet on a running cluster:
- **The adapter passes the environment through.** claude-agent-acp starts Claude Code through the Agent SDK's `query()` with the runner's whole environment, and loads user settings (`settingSources` includes `user`). It sets nothing about tool search itself. The agent layer's `claude-settings.json` sets `ENABLE_TOOL_SEARCH=true`: it's already the default in 2.1.332, and pinning it keeps a change of default from loading every tool upfront.
- **Turning off built-in tools had turned off tool search.** Front agents run without Claude Code's own tools; the runner passed `tools: []`, which also withholds the ToolSearch tool, and without it every MCP tool loads upfront. The runner now passes `tools: ["ToolSearch"]`. `alwaysLoad` matters for front agents only with that change.
- **`alwaysLoad` and instructions.** Claude Code keeps a tool with `_meta["anthropic/alwaysLoad"]: true` loaded unless the server's configuration says otherwise, which ours doesn't. It reads `instructions` from `initialize` and cuts them at 4,096 characters.
- **The model path keeps tool search's fields.** The sandbox calls `api.anthropic.com` itself, with no `ANTHROPIC_BASE_URL`. The core's egress rule for it (`Bree.Models.access/2`) is an `https` rule whose only effect is `replace_headers` for the credential header, and Substrate's gateway replaces that header's value and forwards the request otherwise unchanged. So the `anthropic-beta` header and the body's `defer_loading` and `tool_reference` reach the API.
- **`list_changed` can't be sent.** Claude Code refetches `tools/list` on `notifications/tools/list_changed` only when the server advertises `tools.listChanged`, and the notification needs an SSE stream. Our server is stateless JSON and says `listChanged: false`.
- **Codex** gets the same MCP server as configuration and does no tool search of its own.

## Consequences
- **Definition of done.** A capability is done when it is all of these, which extends ADR 0010:
  - a domain function;
  - in the API and MCP;
  - usable from the CLI;
  - in the catalog: a tool's `catalog/0`, or an entry in `Bree.Catalog.Capabilities` naming its API routes;
  - covered by a discovery eval.
- Adding capabilities doesn't grow every turn's context. What grows is the catalog, which loads only when asked for.
- Breadcrumbs are code in the core, so they're testable and audited, and they can't quietly turn into policy.
- The tool list differs by agent and organization, so Bree's own description of what it can do is honest for the session it's in. The core's MCP server is stateless, has no stream to push on, and advertises `listChanged: false`. The harness lists tools when it starts: a new session, a cold boot or a move to another environment. A resumed sandbox keeps its harness process and its list. So a tool that becomes available (a Slack workspace connected, requests turned on) appears at the next harness start; until then `bree_help` already reports it available, and a call to a tool that's no longer offered is refused as unknown.
- **Open:**
  - Discovery evals: a scenario per capability where someone asks for it in their own words.
  - Retrieval for the catalog search if keywords stop being enough.
  - How organizations add catalog entries of their own, and procedures outside a profile ([0040](0040-agent-profiles.md) covers those in one); `bree-skills` as a repository when procedures outgrow the core.
  - The catalog endpoint needs sign-in; an agent setting up a new install can't read it before it has an organization.
