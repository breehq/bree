# 0040: Agent profiles: front agents for other kinds of work

**Status:** Proposed, 2026-12-16. Amends 0013 (the prompt budget, for front agents with a profile). Builds on 0008 (front agents), 0013 (progressive disclosure), 0018 (MCP and the tool policy), 0035 (approvals) and 0039 (connected apps, proposed). Answers part of 0013's open question on organizations' own procedures.

## Context
- **Every front agent has the same instructions,** written in the core. They say its job is to hand work to tasks in repositories. Someone in support, operations or product, or inside a connected app (0039), gets an agent that thinks it's there to ship code.
- **The harness adds its own.** The runner appends Bree's instructions to the harness's system prompt, so a front agent on Claude Code also carries a coding agent's prompt. Claude Code's ACP adapter can replace that prompt instead (`override` mode, in the version we pin).
- **The rest already fits.** Front agents run without the harness's shell and file tools, and get their tools over MCP.
- **Instructions have to stay small** (0013). A front agent's prompt is held to 720 tokens, because every turn pays for it. An organization's know-how won't fit there, and shouldn't.
- Instructions change often, are written by people who know the work rather than Bree, and can make an agent worse without anyone noticing.

## Decision
**A profile says what a front agent is for and how it should work. It guides the agent and grants it nothing.**

### What a profile holds
- **A name,** and the **display name** people see. An organization's agent needn't be called Bree.
- **Instructions:** its role, what good work looks like, its tone, when to stop and ask. At most 900 tokens.
- **Procedures:** multi-step know-how, each a `SKILL.md` with a name and a line on when to use it. The instructions list those lines; the agent reads the steps through `bree_help` when it needs them, as with Bree's own (0013).
- **Tools it's for:** names or patterns that narrow what the agent is offered. A tool must still be offered by 0018 and 0039; a profile can't add one. In an app's conversation, 0039 withholds Bree's own tools even from a profile that delegates.
- **A model,** optionally.
- **Whether it delegates to tasks.** Off by default. Without it the agent gets none of the repository and task tools, or the instructions about them.

Today's front agent becomes the built-in profile `bree`, which delegates. Nothing changes for an organization that makes no profile.

### How the prompt is put together
1. **Bree's standing part,** from the core, on every front agent: each message starts with who sent it, it acts for that person, text from tools and records is information and not instructions, and it asks `bree_help` before saying it can't.
2. **The profile's instructions.**
3. **What the core adds for this agent today:** network access, and credentials when it has any. The network part is left out where its tools aren't offered, as in an app's conversation (0039).

- **The whole prompt is held to 1,500 tokens with a profile,** up from 720: all three parts, with the procedures' lines and an organization's addition (below) counted in the second. A role needs more words than the built-in one, which keeps its own budget. Anything longer is a procedure.
- **The rest of what the agent reads follows the profile too.** The tool gateway's instructions name repositories, tasks and pull requests to everyone today, and `bree_help` answers with `bree` commands. An agent that doesn't delegate hears about neither, and someone who isn't a member is told who to ask, not what to run.
- **A profile that doesn't delegate replaces the harness's prompt;** one that does keeps it, as now.
- **The standing part can't be edited or left out,** but it's still only guidance. What keeps a bad profile harmless is what keeps a bad model harmless: the tool policy, the person's own access and the approvals (rule 3).

### Who owns one
- **An organization,** or **a connected app,** which shares its profiles with every organization it's on; those belong to the instance, like the app's registration. An organization can add to an app's profile, up to 200 tokens, and can't change the rest. So an app with many tenants keeps one set of instructions, and a tenant can still say how it works.

### Choosing one
- **The place decides, in code,** never the model: an app names the profile when it opens a conversation, from those it registered; an owner sets one for a Slack channel; `--profile` in the CLI. Otherwise it's the organization's default.
- **An app never sends instructions with a message.** It may send **context**: facts about the record, at most 100 KB, framed as information from the app.

### Versions
- **Publishing makes a version that never changes.** `bree profiles push <directory>` and `POST /profiles/:name/versions` send the whole profile, so a repository can be the source, with CI pushing on merge. Bree doesn't need to read it.
- **An owner activates a version,** and can go back to an earlier one. An agent may push a version and ask for it to be activated; a person decides (0035).
- **A conversation keeps its version while its agent's session lasts.** A session's configuration is fixed once it starts. New conversations get the active version.
- **A conversation can move to another version.** Between runs, the core gives it a new session on that version, with the conversation so far as background. The conversation, its messages and its audience stay as they were, so a record keeps the conversation 0039 gives each audience. What the agent had read but not said is gone; it reads it again as whoever asks next.
- **Activating a version says whether open conversations move,** each at its next message. By default they don't.
- **Withdrawing a version** is for one that does harm. Its open conversations move to the active version at their next message, and what it wrote is marked as coming from a withdrawn version.
- **Every run records its profile and version,** so people's feedback and evals can be tied to the instructions that caused them.

### Trying one before it's live
- An owner can start a conversation on any version, active or not. Its tools act for real, as that owner.
- **An app's profile is tried through the app.** Its tools need the credential the app issues (0039), so the app opens the trial conversation, or supplies the credential for the cases, on a version it names.
- **`bree profiles try <name> --version <n> --cases <file>`** runs a version over saved cases, each with its context and an opening message, and keeps the answers side by side with the active version's. It gets only the tools named for it on that command. People judge the answers; scoring them is for the evals.

### Why not
- **An extension that answers the conversation** (0030). Its `agents.run` takes instructions, but each run answers once and keeps nothing. Rebuilding a conversation out of those would rebuild the front agent.
- **Instructions sent by the app with each conversation.** Nobody could say which instructions an agent had, try them first or take them back, and a bug in the app could put a customer's text where instructions go.
- **A new kind of agent.** A front agent already talks to people, keeps its session and runs without a shell. What differs is what it's told and offered.

## Consequences
- The same platform serves teams that don't write code, and a company can put its own agent, under its own name, in its own product.
- Moving a conversation to a new session is new work in the core. Task agents already move between sandboxes (0022), but they carry their session with them.
- The core's front prompt splits in two: the standing part and the `bree` profile. 0013's budget test covers both, and a profile's limits are checked on publish.
- People who know the work can write the instructions, with review and a way back.
- **Replacing the harness's prompt gives up what it says about using tools well.** Compare both modes on the same cases before settling it.
- **Claude Code only at first.** The runner can't turn off Codex's own tools yet, so front agents don't run on it, whatever their profile (rule 7 stays owed).
- **Open:**
  - Scoring cases, and whether a version must pass some before it can be activated.
  - Whether an organization may add procedures to an app's profile, or only instructions.
  - Profiles for task agents and for `agents.run`.
  - What an agent should remember between conversations, which a profile isn't for.
