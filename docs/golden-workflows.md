# Golden workflows

The workflows extensions must support ([ADR 0030](decisions/0030-extensions.md)). Each is an acceptance test: the design is done when each can be written as an extension, with the SDK, using no access the core doesn't give every extension. Each also exposed something the design first lacked; that's noted, with where the ADR answers it.

## 0. An agent builds a workflow from a request
Someone asks Bree in Slack: "when a PR in acme/api has been waiting for review for a day, ping the reviewers in #eng." Bree starts a task in the organization's extensions repository. The task agent reads the extension docs and the event catalog through MCP, fetches recent real `pull_request` and `pull_request_review` events, writes the extension, runs it against those events in a dry run, and opens a pull request showing what it would have done. When it's merged, Bree asks an owner in Slack to approve its permissions (read pull requests in acme/api, post in #eng). Once approved, it runs.

- **Exercises:** discoverability from a sandbox, sample events, dry runs with no network, installation by merge, permission approval by a person.
- **Exposed:** agents are the main authors, so docs, catalog and dry runs are core features, not extras (ADR: *Agents build extensions*).

## 1. Pull request review loop
A pull request opens. Bree reviews it, starts a fixup task for its own findings and any human ones, waits for CI, and reviews again, until the pull request is approved and green, or three rounds have passed, when it asks a person in Slack. If the author goes quiet for two days, it nudges them.

- **Exercises:** starter and continuation events, workflow instance state (rounds, open findings), waits with deadlines, provenance-scoped tools (`report_fixup`, `ready_for_review`), starting and steering tasks, `agents.run` for the review.
- **Exposed:** a loop guard. Bree's own push fires `pull_request.synchronize`, so events carry the principal that caused them (ADR: *Events*).

## 2. Linear issue to merged pull request
Someone labels a Linear issue `bree`. The extension maps the issue's team to a repository, starts a task with the issue's text, links the pull request back on the issue, moves the issue to In Review when the pull request opens and to Done when it merges.

- **Exercises:** an inbound connector (Linear's signed webhooks), a third-party API with an organization secret, correlation across systems.
- **Exposed:** one workflow instance with several keys: `linear:ENG-123` adds `pr:acme/api#42` once the pull request exists (ADR: *Workflow instances*).

## 3. Incident response
A PagerDuty alert fires. The extension posts in #incidents with what it knows and starts an investigation with read-only access to logs. It reports a likely cause with **Roll back** and **Ignore** buttons; a click from the on-call engineer runs the rollback as that engineer.

- **Exercises:** a connector with its own verification, Slack interactions, a person in the loop, acting for the person who clicked.
- **Exposed:** actions taken for a person are authorized and audited as them, for that event only (ADR: *Actions*).

## 4. Scheduled dependency upkeep
Every Monday, for each repository, the extension starts a task to update dependencies, one pull request per ecosystem, and leaves review to workflow 1's extension. If CI fails, it splits the pull request and retries the half that's safe.

- **Exercises:** schedules, fan-out, two extensions composing through events, long-running workflow instance state.
- **Exposed:** schedules with no triggering event, and budgets: 40 tasks at 9 a.m. needs a limit (ADR: *Schedules*, *Registration*).

## 5. Support channel with a custom tool
Messages in #support go to a support agent: other instructions, a cheaper model, no code tasks. It has a `lookup_customer` tool that calls the company's internal admin API with a secret. A question that looks like a bug is handed to a normal task.

- **Exercises:** the message routing decision hook, an organization tool, a secret used by the core for an extension, replacing a core default without reimplementing Slack.
- **Exposed:** tool results quote outside text, so they're labeled with their origin (ADR: *Tools*).

## 6. A project, carried from request to merge
A person asks for a change. A project workflow instance owns the request and its Slack thread. At each event (a task ended, a review landed, CI finished, someone wrote in the thread) it runs a short-lived orchestrator agent with the project's state and the notes its previous decision left. The orchestrator makes one decision, as one tool call: start a task, request a review, merge, wait, or finish. It must leave a note for the next decision. The project's own rules are enforced by those tools, which refuse with the rule stated ("one task per repository at a time").

- **The implementer** is a task, one per repository, continued for fixups. Work that belongs in another repository is a sibling task, started through a tool with a contract between the two changes; the project orders the merges.
- **A gate** runs on every push: deterministic checks first (size, and paths that always need a person), then a short-lived agent reading the diff against the request.
- **A review panel** is several short-lived agents with separate briefs, including one that sees only the diff, plus per-path checks read from the base branch; a lead agent checks contested findings and posts one review.
- **It merges** when the gate passed the latest commit, a review approved it and CI is green, and only in repositories where it may.

- **Exercises:** nearly everything: workflow instances with notes in their state, provenance-scoped tools that refuse with reasons, `agents.run` with isolated contexts and read-only checkouts, reactions without a model, a thread owned by a workflow instance, merging under rules.
- **Exposed:** short-lived agents with no task (`agents.run`), read-only checkouts, publishing decisions to the activity page; open: models from other vendors, and a core-enforced floor on merging protected paths.

## How they're tested

**Golden tests** live in bree-core (`test/golden/`, tagged `golden`) and run in CI on two core nodes. Each runs a real core against a simulated world:

- **The extension under test is real:** TypeScript built with the SDK, from the extensions repository's reference extensions, run as a local worker registered by URL. Workers are started by the test. The review loop also runs hosted: deployed from a build of the extensions repository and reached through its sandbox's runner, with `bree-extension host` as the worker and a stand-in for the egress gateway that signs its calls to the core with the sandbox's identity.
- **Fake GitHub:** an HTTP server holding repositories, pull requests, reviews and check suites. It answers the API calls the core and extensions make, and sends signed webhooks to the core when its state changes, so a test says "CI passed on PR 42" and the extension hears it the way it would in production.
- **Fake Linear and PagerDuty:** they send signed webhooks to connector endpoints and record the API calls they receive. Bree has no Linear support of its own, and doesn't need it: both are reached the way any company system would be.
- **Slack** is the existing test Slack: messages in, posts and button clicks recorded and replayable.
- **Agents are scripted:** the test plays each agent, calling its MCP tools with the agent's identity, so a test can say "the orchestrator chooses to start a task in acme/api" or "the fixup task reports two findings fixed and one declined".
- **Time is controlled:** timers, deadlines and schedules fire when the test moves the clock.

Each test asserts what a person would see: Slack posts, GitHub reviews and merges, Linear updates, tasks started, the audit log, and that nothing happened that wasn't granted.

**Every slice of the build turns more of these tests green.** Faster tests sit under them: the matcher, delivery ordering and workflow instance state in plain ExUnit, and the SDK's own tests and dry runs in its repository.
