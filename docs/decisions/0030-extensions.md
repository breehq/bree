# 0030: Extensions: companies program Bree with code

**Status:** Proposed, 2026-12-11. Builds on 0001 (no agent in the core), 0003 (credentials never in the sandbox), 0009 (organizations), 0013 (progressive disclosure), 0017 (git providers), 0018 (MCP), 0024 (Slack), 0025 (build secrets) and 0028 (coordinators). The wire contract is in [extension-protocol.md](../extension-protocol.md).

## Context
- **Bree stays valuable only if its core stays small.** Tools that try to be everything to everyone, accepting every contributed behavior and option, end up with conflicting configuration nobody can reason about. Every company runs its software development lifecycle differently: how pull requests are reviewed, who gets nudged, when work starts by itself, how incidents are handled. If we build each of those into the core, we build it our way and every company wants it another way.
- **So Bree is extended with code, not configuration.** A company writes its own workflow logic against the events and actions Bree exposes. There is no workflow builder, no rules DSL and no YAML pipeline. Waiting and waking on events must be first class: a review → fixup → re-review loop that runs until a pull request is mergeable is the reference use case.
- **Agents are the main authors.** People will ask Bree, in Slack, for a workflow, and a task agent will write it, test it and propose installing it, inside Bree. Everything an author needs (documentation, the event catalog, sample events, a dry run) has to be reachable by an agent in a sandbox, and installing has to ask a person for whatever permissions it needs.
- **Extensions must not need a core deploy.** They change weekly; the core doesn't.
- **The core holds every credential and enforces every rule (rules 2 and 3).** Extension code is written by an organization's members and their agents, and pulls in third-party packages, so it can't run inside the core: BEAM isolates crashes, not resources or data, and in-process code could read every organization's rows and secrets.
- **The golden workflows** in [golden-workflows.md](../golden-workflows.md) are the acceptance criteria: the design is done when each can be written as an extension with no special access.

## Decision

### Three levels
| | What it's for | Who installs it | Where it runs |
|---|---|---|---|
| **The core** | Mechanisms: identity, policy, audit, sandboxes, gateways, environments, tasks, conversations. Slack and GitHub built in, each with a sensible default behavior. | Bree | The core |
| **Providers** | New surfaces where people talk to Bree, or new git hosts: a bespoke chat tool, GitLab. They need identity mapping, credentials and trust. | The install's operator | In the core, as an Elixir package implementing a behaviour (`Bree.GitProvider`; `Bree.ChatProvider` later), built into the operator's core image |
| **Extensions** | Workflow and tools: anything two reasonable companies would want to work differently | An organization's owner | Sandboxed, outside the core, in any language; TypeScript first |

- Two questions place a feature. **Does it need privileged access or define trust?** Then it's the core or a provider. **Would two companies reasonably want it different?** Then it's an extension, or a core default that an extension can replace through a decision hook.
- New opinionated behavior starts as a reference extension, not core code. Slack stays in the core; who *answers* a Slack channel can be an extension's, by an owner's grant (below). Systems people don't talk to Bree through (Linear, PagerDuty, a deploy pipeline) are reached by extensions' connectors, not providers.

### Events
- **Raw, not interpreted.** An event's `payload` is what the source sent: a GitHub webhook's body, a connector's body. Domain meaning (what a "pull request" is) belongs to libraries such as `@breehq/github`, which companies can fork.
- **The core adds an envelope it vouches for** (protocol, *Events*):
  - `id`, a gap-free per-organization `seq`, `source`, `type` and `action` (GitHub's `pull_request` / `opened`), the source's delivery id, `received_at`;
  - **resources**: what the event concerns, extracted by the core through the provider (the connected repository, the Slack channel), used for visibility and grants;
  - **causation**: the principal behind it (a member, a non-member, Bree for a task, an extension) and, when the core caused it, the task, extension, actor and causing event, with a hop count. The core learns this by recording what it does: pushes through the git gateway by commit, objects it creates through the provider API by id;
  - an allowlist of the source's headers, never credentials or signatures.
- **Bree's own facts** are events with source `bree`: a task started, opened a pull request, ended; an `agents.run` answered; a timer fired; an extension was installed.
- **Order is the core's acceptance order.** `seq` is assigned under a per-organization lock in the transaction that records the event, so it's gap-free and in commit order. Sources don't promise order (GitHub doesn't), so libraries read current state when order matters.
- **Raw events are kept 72 hours** (configurable), enough to catch up waits and debug; the delivery journal keeps what each handler saw and did for longer.
- **Slack messages** enter the stream as ADR 0024 already records them: mentions of Bree, messages in threads Bree or an extension's actor owns, and, new, every message in a channel an extension was granted to **listen** to. Nothing else is recorded. A deleted message's text is removed from its event too.

### Visibility
- An extension sees an event only if it was granted the event's resources: the repositories it may read, the channels it may listen to. An event with no resource needs an organization-wide grant for its source.
- Events about repositories that aren't connected to Bree aren't recorded.

### Subscriptions are data the core matches
- An extension's subscriptions are written in code with the SDK and **compiled to data** when it describes itself: a source, a type, optional actions, and conditions over the payload and the envelope (equals, any of, prefix, exists, array contains, not). There is no expression language: anything finer is the handler's job. The core never runs extension code to decide whether an extension is interested.
- **Matching runs in Postgres-backed tables, per organization, by one router at a time:** an organization's events are routed in `seq` order by a job holding a per-organization transaction lock, which reads past its cursor, matches, writes deliveries and moves the cursor in one transaction. Any node can run it; two can't at once. Static subscriptions are bucketed by source and type (hundreds per organization, scanned in memory per batch). Waits, which number in the thousands, are found through an index on their correlation value: every wait must have at least one equality condition.
- **Non-members don't start actors by default.** On a public repository anyone can open a pull request; a starter subscription only fires for events caused by members unless it opts in.

### Entity actors
- An extension's state is kept **per entity actor**. Its identity is `(extension, actor type, key)`. Each subscription names an actor type and a **key template** (`pr:{repository.id}#{pull_request.number}`), and every event with the same key goes to the same actor: its own state, one delivery at a time, in order. A template over an array (`check_suite.pull_requests[].number`) yields one key per element, or none.
- **Starter and continuation subscriptions.** A starter may create the actor; a continuation is delivered only to an actor that exists. A starter for an existing actor is delivered to it as a continuation. A new actor's first handler may decline it, and then the actor isn't created.
- **Actors are logical.** They aren't processes. The core keeps each actor's state as a JSON document (256 KiB at most) with a schema version and the extension version that wrote it, and serializes its deliveries. A handler runs in the extension's pool of sandboxed workers.
- **One delivery at a time, fenced.** To deliver, the core takes the actor's **lease**: a new attempt number and token on the actor row, with an expiry. Every call the worker makes during that delivery carries the token, and is refused once the lease has moved on. The handler's result is applied as a compare-and-set on the attempt. A handler that outlives its lease (60 seconds by default) can't change anything any more: not state, not effects.
- **What a handler returns**, applied in one transaction with its delivery marked done:
  - its new state, or none to keep it;
  - **waits**: temporary subscriptions with a name, an equality to correlate on, and an optional deadline. A wait is matched against the stream **from the event being handled onward**, not from when it's stored, so an event that arrived while the handler ran isn't missed. When it matches, the wait is consumed and its deadline cancelled in one transaction; when its deadline passes first, the actor gets a `wait.expired` event instead. Exactly one of the two happens;
  - **timers**: named, at a time, replacing a timer of the same name. A timer is a wait for time alone;
  - `done`, which ends the actor, drops its waits and timers, and frees its keys. A later starter for one of them creates a new actor.
- **Keys are claimed during the handler**, as a call (`keys.claim`), so a conflict is an answer the handler gets: a key already belonging to another actor of the extension is never merged or stolen. A claim, like a wait, catches up on the stream from the event being handled, so events for the new key that already arrived are delivered.
- **Delivery is at least once.** A failed delivery is retried with backoff (about an hour in all). Then the actor is **parked**: later deliveries queue up behind it, up to a bound, and owners are told. An owner can retry it (after a fix) or skip the event. A parked actor never moves on by itself, because a state machine that silently skipped an event is worse than one that stopped. A version whose handlers fail across many actors is paused, and its previous version resumed.
- **Actors can address each other within their extension:** `actors.emit` sends an event to another key, creating that actor if asked. It's how a schedule fans out and how an install backfills.
- **A new version takes over each actor at its next delivery.** A worker refuses state written by a later version of its extension.

### Effects are journaled, so retries don't repeat them
- During a handler, a worker calls the core for everything it does (protocol, *Actions*). Each call that changes something carries the delivery and its sequence number within the handler, and the core journals it:
  - **Bree's own effects** (start a task, post to Slack, emit, publish to the activity page) are performed in the transaction that journals them, so they happen exactly once however often the handler is retried;
  - **effects on other systems** (a GitHub review, a Linear update) are journaled as pending before they're sent and completed with the answer. A retry gets the journaled answer instead of sending again. If the core stopped between sending and recording, the retry is told the outcome is unknown, and the handler reads current state instead of guessing;
  - a retry whose call at the same position differs from the journaled one fails as nondeterministic, so the problem is visible instead of doubling an effect.
- Reads aren't journaled. Handlers are expected to make the same calls in the same order for the same event and state, which the SDK's journal-replay test checks.

### Actions: what an extension does
- **Bree's own operations,** as the extension's principal: start, message, stop and read tasks; post, update and add buttons in Slack, in channels it was granted and in threads its actors own; look up a person across Slack, GitHub and Bree; publish to the activity page.
- **`agents.run`:** a short-lived agent for a judgment, with no task, branch or environment: instructions, context, a model, tools, an optional read-only checkout of a repository at a commit, and a JSON schema for its answer, which it must give by calling `respond`, once. It runs on Substrate like every agent (rule 1), is audited and counts against the extension's budget. The answer arrives at the actor as an event. A run can supersede an earlier one of the same name for the same actor.
- **GitHub's API, through the core,** with an installation token the core mints narrowed to the extension's granted repositories and permissions, so GitHub itself enforces the scope. GraphQL is refused, and so are the endpoints that write refs and contents: code changes go through tasks and the git gateway.
- **Other APIs, through the core,** with an organization secret, when both the extension's approved permissions name the secret and the host, and the secret's own grant lets extensions send it there (ADR 0025's egress rule, `for: extensions`): one approval can't send a secret somewhere its owner never meant it to go. HTTPS only, no redirects, resolved once and pinned to a public address, bodies capped. Calls are journaled and audited like GitHub's. (Moving this to the egress gateway is possible later; going through the core keeps the journal.)
- **Acting for a person, only as they intend.** By default an extension acts as itself. A button an extension posts declares, when it's posted, the exact action it authorizes (an action and its arguments); the core stores that intent and shows it on confirmation. A click by a linked member authorizes that one intent, once, with the rights of the extension and of the person combined (both must allow it). Effects through an organization secret are attributed to the person but performed with the secret.
- **Tasks an extension starts run as the extension.** They push through the git gateway with the provider app's identity and commit as its bot. Their pull requests are opened by the app, so a person (not Bree) approves them on GitHub.

### Tools
- An extension can define tools with JSON schemas, namespaced `<extension>__<tool>`.
- **Provenance-scoped tools** are offered only to agents the extension started (its tasks and `agents.run` agents). A call runs in a **call lane**, not the actor's queue: it waits for the actor's lease (bounded by its deadline), runs against the actor's state, may change it, and returns its result or error to the agent directly, never retried. That's how an agent reports back to its workflow (`report_fixup`, `ready_for_review`).
- **Organization tools,** offered to agents by the organization's tool policy, wait until that policy (ADR 0018) is built. Their handlers are keyless.
- Every call passes `Bree.Tools.Policy` and is audited. Tool descriptions are prompt text and are shown in the approval.

### Connectors, interactions and decision hooks
- **Inbound connectors:** an extension declares an endpoint (`/hooks/<org>/<extension>/<name>`) and how to verify it: HMAC with a granted secret over a template of the request (body, or timestamp and body), the header and encoding, multiple signatures, a timestamp tolerance, and where the source's delivery id is, for dedupe. The core verifies, caps the size, rate-limits, and records it as an event. Unverified requests are refused and logged.
- **Interactions:** buttons and menus an extension posts are tagged with it and its actor; a click is an event for that actor, with the person who clicked and, for an intent, the core's confirmation.
- **Routing Slack** is by an owner's grant, not a synchronous hook: a channel granted to an extension to **route** sends every message in it to the extension as an event, and Bree's front agent stays out; a thread an extension's actor posted into with `own_thread` sends every reply to that actor; `slack.handoff` gives a thread back to Bree's front agent. A channel granted to **listen** sends every message to the extension too, and Bree still answers mentions. When the routing extension is paused or broken, messages queue for it and the person is told; nothing falls back to the default agent, whose powers the routing may have existed to withhold. The extension's own agents (`agents.run`) carry only the tools and model it chose, so a support channel can't start code tasks unless the extension does.
- **Decision hooks**, synchronous points where an extension replaces a core default inline (allowing a tool call, choosing a task's model), wait until a workflow needs one: each must have a deadline and fail closed.

### Registration, permissions and installation
- An extension describes itself **from its code**: the SDK answers `describe` with its actor types, subscriptions, schedules, tools, connectors, hooks, and **permissions** in a fixed vocabulary (protocol, *Manifest*). Nothing is declared twice. The core renders approval text from that vocabulary, never from strings the extension supplies, in plain words ("read code" for `contents`), with each Slack channel's current name from Slack beside its id.
- **Undeclared means denied.** The core routes only what an extension subscribed to and may see, and refuses any action outside what it declared and was granted.
- **Approval is by an owner, of an exact build.** A version is identified by its artifact's digest. Installing it, or upgrading to one that needs more, needs an owner to approve exactly what's new; an upgrade that needs nothing new goes live only if a human member merged it. Approvals, grants and an extension's secrets can't be managed by any agent identity: not by MCP, not by an actor token, not by a tool acting for a person.
- **Owners are asked in Slack,** each owner with a linked account by direct message, with Approve and Decline. Each message is recorded, and once the version is decided (a click, the CLI or the API) or replaced, every copy is edited to show the outcome, who and when, without buttons. When nobody can be asked (Slack not connected, no owner linked, every message failed), the version keeps why: the CLI and the activity page show it, and it's logged as an error and audited as `extension.approval_undelivered`.
- **Budgets:** each extension has limits on concurrent tasks and agents and on runs per day; past one, the action is refused with the reason and when to try again, and extensions retry on a timer.
- **Loop guard:** each event's hop count limits chains of extensions acting on each other's effects, and each actor has a rate limit; both park the actor rather than spin.

### Where extensions live and run
- An organization keeps its extensions in a repository it connects to Bree and an owner names, one directory per extension, named after it. The repository is an environment like any other (ADRs 0016, 0023): its definition builds the extensions, with a lockfile and scripts disabled, and defines a command service, `extension-worker`, that serves them (`bree-extension host`).
- **A merge to the default branch deploys** (subject to the approval rules above). A push records the head and who pushed it; a member counts only when GitHub names a person who is one, not a bot, an extension's commit or an outsider. Once a build of the head is ready, Bree lists and describes the extensions in a throwaway sandbox of the build with no egress, and records a version of each that changed, identified by the build's digest and its manifest. An extension the head no longer has is paused.
- **Workers run on Substrate,** one sandbox per version, forked from the build and serving that extension alone, so no extension's code runs beside another's delivery tokens. Its egress policy allows the core and nothing else. The core reaches it only through its runner (`/v1/proxy`), so it listens on localhost and holds no secret. Its calls reach the core through Substrate's egress gateway, which injects the sandbox's actor JWT; a call with a hosted version's token must come from one of that extension's workers. A version goes live once its worker is ready and describes itself as it did at deploy. Idle workers are suspended and a request resumes them; workers of versions no longer live are retired, then deleted. One worker per version handles its deliveries concurrently; a pool scaled with the queue waits for a measured need.
- **Workers registered by URL,** for development and tests, are allowed only when the operator enables them, only by an owner, and are signed both ways.
- **The protocol is language agnostic:** HTTP and JSON, versioned. The TypeScript SDK (`@breehq/extension`) comes first.

### Agents build extensions
- **Discoverable from inside Bree.** Platform MCP tools let an agent read the extension documentation for the running version, list the event types the organization receives with their shapes, fetch redacted samples of recent events it may see, list installed extensions and what they subscribe to, and read an extension's deliveries, parked actors and logs.
- **The SDK ships its documentation** (written for agents first) and a template for an extensions repository with an `AGENTS.md` on how to build, test and propose an extension.
- **Dry runs in a sandbox with no network:** the SDK runs handlers against recorded events with every call answered from a script and recorded, so an agent can show what its extension would have done.
- **Proposing is opening a pull request.** A person merges it; the permission request goes to an owner.

### Observability
- Every delivery, handler result, call and refusal is a structured log line with `org`, `extension`, `version`, `actor`, `key`, `event` and `delivery`, and every effect is audited. The delivery journal keeps, per delivery, the event, the calls with their results, and the state's change, for agents to debug with. The activity page shows actors and what extensions publish.

## Consequences
- The core gains an event stream, a router, actor and delivery tables, a journal, an extension principal and a short-lived agent kind. Its workflow opinions can move out over time.
- Companies get full control in code, without forking or redeploying Bree, and their agents can do the work for them.
- Handlers must make the same calls in the same order for the same input. The SDK says so and tests for it; the journal turns a violation into an error, not a double effect.
- The provider apps need more events and permissions (GitHub: checks, statuses, workflow runs; Slack: channel history for listening, DMs, commands). Existing installations accept the new permissions once.
- State and events live with the organization's other data (rule 5), so cells need nothing new.
- **Built** (bree-core, bree-runner and bree-cli, branches `extensions` and `extensions-hosting`): everything above but decision hooks. Golden workflows 0 to 6 run as tests on two core nodes with the real TypeScript workers (`mix test --only golden`), against fakes of GitHub, Slack, Linear, PagerDuty and a deploy API, and the review loop runs again hosted: built from the organization's repository, its worker a sandbox reached through the runner, its calls carrying the sandbox's identity.
- **Next:** worker pools scaled with the queue, organization tools with ADR 0018's policy, the GitHub app widening reaching existing installs, running golden tests in CI with the extensions repository.
- **Open:** models from vendors other than our two harnesses' (a plain-model agent type for judgments is the likely answer); a core-enforced floor on merging changes to protected paths beside an extension's own rules; outgoing webhooks for companies that want their own server (cut for now).
