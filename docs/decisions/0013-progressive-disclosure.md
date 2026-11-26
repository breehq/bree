# 0013: Bree discovers what she can do, as she needs it

**Status:** Accepted, 2026-11-26.

## Context
- Two failures pull in opposite directions:
  - **She claims she can't.** Bree tells someone she can't do something we built her to do.
  - **We overload her prompt.** We avoid the first failure by putting every capability, procedure and system detail into her prompt at session start. That costs tokens on every turn, dilutes attention, and gets worse with each feature.
- What Bree can do also depends on context: which organization, which connections it has, the person asking, the conversation's intent, and whether she's a front agent or a task agent (ADR 0008). A static prompt can't say what's true for this turn.
- The harnesses already disclose things progressively. A skill shows only its name and description until it's used, and MCP tools carry their own descriptions.

## Decision
**Bree's self-knowledge is layered. Each layer is small, and points to the next.**

1. **The prompt is a map, not a manual.** Session instructions carry only who Bree is, her standing rules, what kind of agent she is, and where to look next. They have a token budget enforced by a test. A capability doesn't earn space there; a pointer to it might.
2. **Tools describe themselves.** The core's MCP tools are the main surface. Each one's name and description say what it does and when to use it. An agent sees only the tools that apply to it, filtered by its kind, its organization's connections and its policy, so the list stays short and true.
3. **One capability catalog, generated from code.** Every capability has a short entry: what it does, when to use it, what it needs (a connection, a scope, an approval), and how to set that up. The domain functions and their API and MCP definitions generate the catalog. It is the source for:
   - the CLI's `help --json`;
   - the API's documentation;
   - a `bree_help` tool that Bree calls with a question ("can I open a PR?", "how do I watch a task?") and gets back only the relevant entries.
4. **Procedures are skills.** Multi-step know-how ("triage a failing CI run", "set up a Linear connection") lives in skills, which the harness loads only when they apply (`bree-skills`, the organization's own configuration).
5. **The core leaves breadcrumbs in the moment.** When a turn's context makes something relevant, the core adds a one-line hint to the turn's framing, chosen in code. For example: a person mentions a pull request, and the organization has no GitHub connection; or a task finished, and its result is waiting. The hint names the tool or skill to use. It isn't a rule: rules stay in code (rule 3).

**Bree checks before she says no.** Her standing instructions say: before telling someone she can't do something, ask `bree_help`. If it's possible but missing something (a connection, a scope, an approval), she says what's missing and how to get it, rather than refusing.

**Evals hold both ends:**
- **Capability.** For every capability, a scenario where someone asks for it in their own words, and Bree finds it and does it, or says exactly what's missing.
- **Budget.** The session prompt and the always-visible tool descriptions stay within their token budget.

## Consequences
- **Definition of done.** A capability is done when it is all of these, which extends ADR 0010:
  - a domain function;
  - in the API and MCP;
  - usable from the CLI;
  - in the catalog;
  - covered by a discovery eval.
- Adding capabilities doesn't grow every turn's context. What grows is the catalog and the skills, which load only when asked for.
- Breadcrumbs are code in the core, so they're testable and audited, and they can't quietly turn into policy.
- The tool list differs by agent and organization, so Bree's own description of what she can do is honest for the session she's in.
- **Open:**
  - How the catalog is searched: exact sections at first, retrieval if it grows.
  - How organizations add catalog entries for their own skills and tools.
