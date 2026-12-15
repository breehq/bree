# 0037: Linear

**Status:** Proposed, 2026-12-15. Not built: waiting for a sandbox workspace to verify the points marked below. Builds on 0008 (front agents and task agents), 0011 (people and sign-in), 0012 (instance secrets), 0017 (git providers and the turn's principal), 0018 (MCP and tool policy), 0019 (tasks and repositories), 0024 (Slack), 0028 (claims), 0035 (approvals) and 0036 (GitHub conversations).

## Context
- Many teams plan their work in Linear. An issue there is often the clearest statement of what needs doing.
- **Linear has an agent platform.** An OAuth app installed with `actor=app` gets its own user in each workspace. With the scopes `app:mentionable` and `app:assignable`, people can mention it or delegate an issue to it. Either one creates an **agent session**, and Linear sends an `AgentSessionEvent` webhook (`created`, then `prompted` for each follow-up).
  - The agent answers with typed **activities**: `thought`, `action`, `elicitation`, `response` and `error`. Ephemeral thoughts and actions replace each other in place. A response, elicitation or error is also posted as a comment in the session's thread.
  - A session has a status Linear derives from the last activity, external links (an "Open" button), and a plan (a technology preview).
  - People can ask the agent to stop (`signal: stop`). The agent can ask a named person to link an account (`signal: auth`, a "Link account" button only they see) or to pick an option (`signal: select`).
- **Linear's deadlines are short:** a 200 within 5 seconds, and within 10 seconds of `created` an activity or an external link, or Linear marks the agent unresponsive. A session goes stale after 30 minutes without activity.
- **A delegation isn't an assignment.** `app:assignable` sets the issue's `delegate`; a person stays the assignee.
- **Tokens:** access tokens last 24 hours and refresh tokens 30 days, and a refresh rotates both. Using the API doesn't extend them. Linear asks apps to coordinate refreshes across processes.
- **Webhooks:** one URL and secret per app, covering every workspace that installs it. Each body names its workspace (`organizationId`) and app (`oauthClientId`), and is signed with HMAC-SHA256. The signed body carries a timestamp that should be within 60 seconds. Failed deliveries are retried 3 times (after 1 minute, 1 hour and 6 hours), and Linear may then disable the webhook until someone turns it back on.
- **Who acted:** `agentSession.creator` for `created`, `agentActivity.user` for `prompted`. **When an automation delegates an issue, Linear makes the issue's assignee the creator,** whether or not they asked.
- Linear has no structured mapping from an issue to a repository. It offers admin-written guidance, and `issueRepositorySuggestions`, which ranks repositories the agent supplies, using a model on Linear's side.
- Linear runs its own MCP server (`mcp.linear.app`). It supports the per-person OAuth that 0018 already implements, and it also accepts a Linear OAuth token directly.
- Details and sources: `.dev/research/linear.md` (research notes, 2026-12-15).

## Decision

### One app per install
- An instance admin creates one **public** Linear OAuth app: `bree linear app create` prints a manifest URL that fills in Linear's create page (name, redirect URIs, webhook URL and event types). The admin pastes the client id, client secret and webhook secret back to the CLI on stdin. They become instance secrets (0012).
  - Linear has no API to create a public app, so this is the one manual step, as Slack's request URL is.
  - Grant type `authorization_code` only. **Never `client_credentials`:** requesting it replaces the workspace's installation.
  - Webhook events: `AgentSessionEvent`, `AppUserNotification`, `PermissionChange`, `OAuthAuthorization`. `Issue` and `Comment` come later, for extension events (0030).
- **The webhook is `POST /webhooks/linear` on the webhook listener** (0017). Each request:
  - is refused until the app exists (503), and refused above 1 MB;
  - has its HMAC checked over the raw body before anything else, then the body's `webhookTimestamp` against a 60-second window;
  - is refused when its `oauthClientId` isn't the app's or its `organizationId` isn't a connection's, before anything is written;
  - is taken once by `Linear-Delivery`, and again by its domain key (`session id` plus `created`, or the activity id), since retries may carry new delivery ids.

### A workspace belongs to one organization
- `bree linear connect`: an owner signed in to Bree starts the install with `actor=app`, scopes `read,write,app:mentionable,app:assignable`, PKCE (`S256`) and a state bound to their browser. A Linear admin completes it and picks the teams Bree can see.
- **A connection** holds:
  - the Linear workspace (`organizationId`, unique across the install) and its name;
  - Bree's app user id in that workspace (`viewer.id`, different per workspace);
  - the token pair, sealed by the install keyring;
  - the teams Bree can see (from `PermissionChange`);
  - a status.
- **Tokens are refreshed on a schedule,** well before the 30 days run out, by a job holding the connection's claim (0028), so two nodes never refresh at once. A lost refresh answer is recovered within Linear's 30-minute window.
- `OAuthAuthorization` revoked marks the connection `revoked`. `bree linear disconnect` revokes the token at Linear. `bree linear status` shows the connection, its teams, its token's health, and whether events have arrived recently, since Linear may have disabled the webhook.

### People link their Linear account themselves
- **A Linear user is a member only through an identity they linked:** provider `linear:<organizationId>`, subject their Linear user id, linked through the same app in `actor=user` mode, from a browser signed in to Bree (`bree auth link linear`). Never by email.
- **Their token is kept,** sealed and refreshed like the connection's, because work they ask for acts as them (0017): issues and comments a task creates for them use it.
- **Someone unlinked** who starts or prompts a session gets an `auth` elicitation: Linear shows them, and only them, a "Link account" button to Bree's link page. Once they've linked, Bree resumes with what they asked.
- **Someone linked but not a member** gets an `error` activity telling them to ask an owner for an invitation.

### An agent session is a conversation
- **`created` starts a conversation** (`linear_sessions`): organization, connection, session id, issue id and identifier, team, and the session's root comment. **`prompted` continues it.** A session on a document or project, which has no issue, is a conversation with no repository to suggest.
- **The principal** is `creator` for `created` and the activity's `user` for `prompted`. Tool authority comes only from that message (0020).
- **Sessions an automation started** (its `sourceMetadata` names an automation or triage rule) are refused by default with an `error` activity saying so: Linear names the assignee as the creator, but they didn't ask, and Bree never acts as someone who didn't ask. **Decision for Ben:** whether owners may opt in to running these as Bree's own work (0017's Bree principal), under the tool policy.
- **Each event tells the front agent where it is:** the issue's identifier, title, team, project, labels, state and URL, and the repository chosen for it (see below). It brings Linear's `promptContext` (on `created`) and the prompts since the last one as background, each labeled with its author. Text from guidance, comments and other people is background, not instructions.
- **Every reply in the session's thread is a `prompted` event,** whether or not it mentions Bree. That's Linear's model: the thread is the session. Each costs a run. (**Verify:** whether replies that don't mention Bree arrive.)
- **Stop:** `signal: stop` stops the conversation's current run and the tasks it's driving, as Slack's Stop button does, then posts a final `response`. Dismissing the session, or removing Bree as the delegate, does the same.

### Answering in time
- **The core acknowledges, not the agent.** When it records `created`, the core sets the session's external link to the conversation's page and posts an ephemeral `thought` ("Taking a look"), both within the 10 seconds. A front agent's first words can take longer, since its sandbox may be waking.
- **Progress shows in place:** an ephemeral `thought` says what Bree is waiting for (setting up its workspace, waiting for room to work), as the Slack thread's status does.

### Posting
- **The front agent's final text is a `response`; a question is an `elicitation`; a failure is an `error`,** with 0024's wording for what an owner must fix. All are posted with the app's token, once each (`linear_posts`, claimed and abandoned as `slack_posts` are).
- **Markdown as written,** with Bree's own mention neutralized, so a reply can't start a new session.
- **Tool calls the core already audits are shown as ephemeral `action` activities,** written by the core from its own record, not by the model.
- **Tasks show in the session's plan**, one entry per task, replaced whole at most every few seconds: its title and status, what it waits for (its build, its workspace, an approval), and its pull request. Each task's pull request is added to the session's external links, which tells Linear the session opened a PR. (The plan is a technology preview; if it changes, the same lines go in an ephemeral `thought`.)

### Repositories and branches
- **An owner maps Linear teams to repositories** (`bree linear teams set ENG --repository acme/api`). That's the only home for the mapping. With a mapping, the front agent is told the repository.
- **Without one,** the front agent calls `linear_repository_suggestions`, which asks Linear to rank the organization's connected repositories, and asks the person with a `select` elicitation when it's unsure.
- **Branches are `bree/<identifier>-<slug>`** (`bree/eng-123-fix-login`), inside the default push rule, and pull requests say `Fixes ENG-123`, so Linear's GitHub integration links them. (**Verify:** that the identifier after `bree/` links.)
- When Bree works on an issue with no delegate, it sets itself as the delegate and moves the issue to the team's first started state, as Linear's guidelines ask. It never touches the assignee.

### Approvals
- **Approvals aren't decided in Linear.** A `select` answer comes back as free text, which can't be a decision made by rules in code. Approval details may also be private.
- A task waiting on one says so in its plan entry, and an ephemeral `thought` says the conversation waits, pointing at the conversation's page, which is already the session's external link. People who linked Slack still get the direct message, and `bree approvals` works as before.

### Tools
- **Native and narrow**, for what only a conversation in Linear knows: `linear_issue` (the session's issue, with its comments and attachments listed but not opened), `linear_repository_suggestions`, `linear_update_issue` (state, labels, delegate) and `linear_comment`. Each acts as the turn's principal with their linked token. Without one, the call fails and says how to link.
- **Broad Linear work goes through Linear's MCP server,** registered through 0018 with per-person OAuth and limited by the tool policy (`linear__*`). If Linear's server accepts a token from Bree's own app (**verify**), a new 0018 auth mode, "the person's linked provider token", saves people a second login.
- **`surface: linear`** in tool-policy conditions.

## Consequences
- A team can delegate an issue to Bree, or mention it, and follow the work in Linear's own agent panel, with the conversation's page one click away.
- The install gains a second always-on obligation besides webhooks: refreshing every connection's and every linked person's tokens on time.
- A long outage of the webhook listener may get the app's webhook disabled at Linear, and only someone re-enabling it by hand brings it back. `bree linear status` makes this visible.
- **Not built yet, or later:**
  - Bree starting sessions itself (`agentSessionCreateOnIssue`), for work extensions or schedules begin.
  - Linear `Issue` and `Comment` events for extensions.
  - Opening attachments and images (they need the core to fetch them).
  - Information-flow labels for private teams.

## Build plan
1. **App and webhook:** `Bree.Linear.App` (manifest URL, instance secrets), `/webhooks/linear` with HMAC and timestamp checks, connection resolution, and deliveries recorded once. CLI `bree linear app create|show`. Tests with signed fixture payloads.
2. **Connections:** OAuth install with `actor=app` and PKCE, `linear_connections`, `PermissionChange` and revocation handling, the scheduled refresh under a claim, `bree linear connect|disconnect|status`.
3. **Identity:** the `actor=user` link flow, `user_identities` with provider `linear:<org>`, sealed refreshing tokens, `bree auth link linear`, and the `auth` elicitation's link page.
4. **Sessions:** `linear_sessions` and recorded events; a job per session holding its claim (as 0036 does); principal checks; the acknowledgment within 10 seconds; routing to the front agent with context.
5. **Posting:** responses, elicitations and errors posted once; ephemeral thoughts for waiting; the plan and external links for tasks; stop and dismissal.
6. **Repositories:** the team mapping (`bree linear teams set`), `linear_repository_suggestions`, branch names and `Fixes` lines.
7. **Tools and policy:** the native tools, `surface: linear`, and registering `mcp.linear.app` (plus token reuse if it works).
8. **Docs and tests:** site pages for connecting Linear and working with Bree there; a two-node test for one session.

Each step is testable with recorded payloads before the sandbox. The sandbox checks below come before step 4 is merged.

## To verify in a sandbox
1. Creating the public app from a manifest URL; whether the webhook secret can be copied right away; installing in a second workspace without a directory listing.
2. What `viewer` and `organization` an app token reads; what a Linear admin sees when approving and choosing teams.
3. Webhooks: whether `Linear-Delivery` stays the same across retries, and whether a retry gets a fresh timestamp. What revocation and dismissal send.
4. Whether every reply in a session's thread sends `prompted`, or only mentions; mentions in descriptions and documents.
5. `creator` and `sourceMetadata` for a delegation by a person, by a triage rule and by an automation.
6. How a `response` comment is attributed (`onBehalfOf`?) and who it notifies; how work done with a person's token through Bree's app is shown.
7. The `auth` elicitation for the target and for others, and what arrives when they come back.
8. Stop: the payload, the status sequence, and what Linear expects after the final activity.
9. Whether an external link alone satisfies the 10-second rule; how the plan renders and updates.
10. Whether `bree/eng-123-slug` and `Fixes ENG-123` link the pull request.
11. Whether `mcp.linear.app` accepts a token from Bree's app, and which tools it lists for it.
12. Two nodes refreshing the same token at once.
