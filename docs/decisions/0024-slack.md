# 0024: Slack

**Status:** Accepted, 2026-11-29. Builds on 0008 (front agents and task agents), 0009 (organizations), 0011 (people and sign-in), 0012 (secrets), 0017 (the webhook listener) and 0020 (the ACP bridge).

## Context
- Slack is where most of a team talks, so it's where most people will meet Bree. Many of them have no GitHub account.
- Bree must answer quickly even while work runs for tens of minutes (0008), and it must never act on someone's behalf without knowing who they are.
- An install hosts many organizations, and each connects its own workspace.
- Slack's Events API wants an answer within 3 seconds and retries otherwise. A channel mention arrives as two events (`app_mention` and `message`). Rate limits come back as an HTTP 429 or as `ratelimited` in a 200.
- Lessons from an earlier Slack bot:
  - **Keep:** a reply path that only verifies, records and answers; deduplication that treats a retry as a recovery signal; one ordered writer per conversation; a thread as the context boundary.
  - **Avoid:** linking accounts by matching email, one workspace and one token for everything, a gate that fails open when unconfigured, formatting rules given to the model in its prompt, and dropping a message when handling it fails.

## Decision

### One app per install
- The install has one Slack app, created from Bree's manifest by an instance admin: `bree slack app create`.
  - The CLI takes an app configuration token on stdin. The core calls `apps.manifest.create` with it and doesn't keep it.
  - The client and signing secrets are instance secrets (0012).
  - Slack wants the Request URL verified by hand once, in the app's settings.
  - When the manifest changes, `bree slack app update` applies it with a new configuration token (`apps.manifest.update`). Each workspace approves new scopes when an owner runs `bree slack connect` again. A call missing a scope fails with an error naming the scope and those two steps.
- The manifest asks only for what's routed:
  - **Scopes:** mentions, the four message histories (channels, private channels, DMs, group DMs), `chat:write`, reactions, `users:read`, and `channels:read` and `groups:read` to list channels.
  - **Events:** `app_mention`, the four `message.*` events, `app_uninstalled`, `tokens_revoked` and `user_change`.
  - Interactivity, and token rotation.
- **Channels by name.** `bree slack channels`, the API and the `slack_channels` tool list the workspace's unarchived channels with `conversations.list`: name, id, whether private, whether Bree is in it. Each core node keeps the list for a few minutes per workspace. A private channel (Bree must be in it to see it) is listed only to a person who is in it too, through the Slack account they linked.
- Events and button presses arrive on the webhook listener (0017), at `/webhooks/slack/events` and `/webhooks/slack/interactions`.
  - Each request's signature over its timestamp and raw body is checked before anything else.
  - Requests older than 5 minutes are refused.
  - Until the app exists, every request is refused with 503.
  - Bodies are capped at 1 MB.

### A workspace belongs to one organization
- An owner connects a workspace with an OAuth install (`bree slack connect`). The browser must be signed in to Bree as that owner, and the callback must carry the state this browser was given, so nobody can install into someone else's organization.
- **A connection** holds:
  - the workspace (`team_id`, unique across the install);
  - Bree's bot user;
  - the bot token and its refresh token, sealed by the install keyring;
  - a status.
- Org-wide Enterprise Grid installs are refused.
- **Events from a workspace no organization connected are refused**, and logged. There is no unconfigured mode that lets everything through.
- `app_uninstalled` and a revoked bot token mark the connection `revoked`. An owner reconnects with `bree slack connect`, or disconnects with `bree slack disconnect`, which also revokes the token at Slack.

### People link their Slack account themselves
- **A Slack user is a member only through an identity they linked:**
  - the provider is `slack:<team id>` and the subject is their Slack user ID (0011);
  - they link it by signing in with Slack (OpenID Connect) from a browser signed in to Bree;
  - an email match never links anyone, because another workspace's admin controls that profile's email.
- **Someone unlinked who talks to Bree** gets a private (ephemeral) message with the link, once per thread, and nothing they say reaches an agent.
- **Someone linked but not a member** of the connection's organization is told to ask for an invitation.
- **When Slack says a user was deactivated** (`user_change`), their link is removed.
- **People from another workspace in a shared channel** are ignored. They aren't principals, and their messages don't reach an agent.

### A thread is a conversation
- **Only a mention reaches Bree.** A message reaches the front agent only when it mentions Bree, in a channel, a group DM or a thread it's already in. In a DM with Bree alone, every message is for Bree.
  - Every agent run costs model time, so nothing else is sent to an agent.
  - Every other message is dropped without being recorded.
- **The first mention in a thread starts a conversation.** The thread is the conversation (`slack_threads`), and Bree always replies in it.
- **Each mention catches up.** A thread keeps the latest message Bree took in (`seen_ts`). A mention brings the thread's messages since then as context, before the mention itself:
  - read with `conversations.replies` between that message and the mention, paginated;
  - Bree's own posts left out, since the conversation already has them;
  - each message labeled with its author, marked when it's from an app or another workspace;
  - capped at the latest 200 messages and 40,000 characters, saying how many were left out, or that the thread was too long to read in full;
  - framed as background, followed by the mentioner's message.
- **A mention from someone Bree can't act for** (unlinked, or not a member) doesn't move the thread's catch-up point, so it reaches the next mention as context.
- **An edit** that adds a mention of Bree counts as a new mention. Other edits change nothing. This is why the app still subscribes to the `message.*` events.
- **A deleted message's text** is removed from the conversation. The audit log keeps that it existed.
- **The sender of each message is its principal.** Tool authority comes only from the principal of the message a run acts on (0020), never from earlier context.

### Taking messages in
- **The reply to Slack only verifies, resolves and records:**
  - it verifies the signature;
  - it resolves the workspace to its organization;
  - it records the message once per `(workspace, channel, ts)`, with Slack's event held until the message is handled;
  - then it answers 200.
- **Both events of a mention, and Slack's retries, become one record.**
- **Each thread has one process (`Bree.Slack.ThreadServer`):**
  - it handles the thread's messages in order;
  - it is the thread's only writer, among all core nodes: it runs on the instance that holds the thread's claim ([ADR 0028](0028-coordinator-ownership.md)).
- **When a message is handled:**
  - the sender is resolved;
  - the conversation is started or continued;
  - mentions become names and Slack's links become plain URLs;
  - files are listed but not opened;
  - the thread's status acknowledges it (see Posting).
- **A message that isn't handled,** for example across a restart, is handed back by a sweeper. After 3 failed attempts it's marked failed, and the sender is told.

### Posting
- **The front agent writes plain Markdown.**
  - The core posts it as Slack's `markdown_text`.
  - `@here`, `@channel`, `@everyone` and group mentions are neutralized, so a reply can't ping a whole channel.
  - Text past Slack's limit is cut, closing an open code block, with a note.
- **A reply streams while the agent writes** (`chat.startStream` / `appendStream` / `stopStream`).
  - When the run ends, the run's log decides the final text.
  - A reply that couldn't stream is posted whole.
- **A thread never waits in silence.** Bree shows what it's doing and why it waits, with as much detail as helps, but only in places that update in place or go away: the thread's status, reactions it removes, the task's status message, ephemeral notices. A change of state never adds a post of its own.
  - From the moment a message is taken in until the reply starts, the thread's status (`assistant.threads.setStatus`) says Bree is thinking, and why it's slow when it is: setting up its workspace (creating its sandbox, the first time, or waiting for the organization's runtime), waking up, or waiting for room to work. Posting clears it.
  - Slack shows a thread's status only inside the thread. So a message that starts a thread, where whoever sent it is looking at the channel, gets a 👀 reaction when it's taken in, removed once the reply starts or when the message fails. A reply inside a thread gets only the status.
  - A message still waiting after 90 seconds gets one post saying so, before Slack's two-minute limit on a status runs out.
  - A message that fails gets a post saying why, and a ⚠️ reaction that stays after the thread moves on.
  - **What an owner must fix is said plainly.** When the agent's sandbox can't be set up because the organization's runtime failed, or because it has no model credential, the post names the organization and the command an owner runs (`bree orgs retry`, `bree secrets set anthropic`). The failure carries a code for this (`runtime_failed`, `no_model_access`), never matched from its text; the detail stays in the logs and `bree orgs show`. Anything else is "a problem on my side", with the error.
- **Each run's reply is posted once** (`slack_posts`), and each post is audited.
  - A reply is owed from the moment its run ends: a `pending` post, written with the run's end. A sweep hands replies still owed back to their threads.
  - A post is claimed before Slack is called (`posting`), and Slack's answer is kept after (`posted`, with the message's `ts`). A streamed reply keeps its message's `ts` and how much it has sent (`streaming`), so the thread's next server carries the stream on in the same message.
  - **A missing post is better than a second one.** A claim left without an answer for longer than any call to Slack lasts was made by a server that stopped mid-call, and Slack may or may not have the post. It's marked `abandoned`, logged as an error with its run, task or message, and never posted again.
- **A failed run with no output** gets a short apology naming the run.
- **Each task started from the thread has one status message there,** edited as the task changes, at most once every few seconds so a fast build can't run into Slack's rate limits. It shows:
  - the status, repository, branch and pull request. While the task works, the status says what it waits for: its environment's build, with the steps running and how many are done (and `bree builds follow <build>`), then its workspace being set up, then working;
  - how to follow the task from the CLI (`bree tasks show <task>`);
  - Stop and Cancel buttons while they mean something.
- **A button press is checked for the person who pressed it:**
  - they must be linked, be a member and be able to see the task;
  - it's audited;
  - it's enqueued as a job before Slack has its answer, and handled after;
  - A refusal is shown only to them, with `chat.postEphemeral`: Slack's response URL lets its holder post, so it isn't kept.

## Consequences
- A team can work with Bree entirely in Slack. Someone new links their account once, from the link Bree sends them privately.
- **The app receives every message in every channel it's in,** to see edits that add a mention. The core drops everything that isn't a mention without storing it, so only mentions cost agent time.
- **People talk among themselves in a thread for free.** Bree reads what they said only when someone mentions it.
- **A connection's identities are per workspace.** A person in two workspaces links each one.
- **Not built yet:**
  - **External context.** Messages from people in shared channels, unlinked people and other apps reach the agent only as catch-up context.
  - **Audience checks.** Who can see a conversation isn't computed or enforced when content moves between conversations; that waits for tools that read Slack.
  - **Slack tools for agents.** No tools for reading other threads or searching.
  - **Install-wide rate-limit budgets.** Each call waits out a rate limit, up to 30 seconds.
  - **Opening attached files.**
- **The PoC and CLI show Slack conversations like any other,** because a Slack thread is just a conversation.
