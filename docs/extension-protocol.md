# Extension protocol, version 2

The contract between the core and an extension's workers ([ADR 0030](decisions/0030-extensions.md)). HTTP and JSON. Field names are `snake_case`. Times are RFC 3339 UTC strings. Unknown fields are ignored by both sides, so either can add optional fields within a version.

### Changes from version 1

Actors were renamed workflow instances. Every `"protocol": 1` is `"protocol": 2`, and:

- manifest `actors` is `workflow_instances`; `schedules[].actor_type` and `tools[].actor_type` are `workflow_instance_type`;
- the `actor` object in `/handle` and `/tool` bodies is `workflow_instance`, with the same fields;
- `causation.actor_id` is `causation.workflow_instance_id`;
- the action `actors.emit` is `workflow_instances.emit`, and the event it delivers is `workflow_instance.emitted`.

## Transport

- **The core calls the worker** at its base URL: `POST /describe`, `POST /handle`, `POST /tool`.
- **The worker calls the core** at the `api` URL it's given, `POST <api>/<action>`, with `bree-token: <token>` from the delivery or call it's working on.
- **Workers registered by URL** are signed, core to worker: every request carries `bree-signature: t=<unix seconds>,v1=<hex HMAC-SHA256 of "<t>.<body>" with the worker's secret>`. A worker refuses a signature older than 5 minutes or one that doesn't verify.
- **Hosted workers** (below) are reached only through their sandbox's runner (`/v1/proxy/<port>/<path>`), which verifies the core's token, so they check no signature and listen on localhost. Their calls to the core leave `Authorization` to the sandbox's egress gateway, which puts the sandbox's Substrate actor JWT there; the core refuses a call with a hosted version's token that doesn't come from one of that extension's workers.
- Responses are `200` with JSON. Any other status, a timeout or malformed JSON is a failed attempt.

## Events

```json
{
  "id": "0193...",               // UUIDv7
  "seq": 1042,                   // gap-free per organization, in the core's acceptance order
  "version": 1,
  "source": "github",            // github | slack | bree | schedule | connector
  "type": "pull_request",        // the source's event type
  "action": "opened",            // payload.action for GitHub; null when the source has none
  "received_at": "2026-12-11T09:00:00.123Z",
  "source_delivery_id": "a1b2-...",
  "connector": null,             // "<name>" for source=connector
  "resources": {
    "repository": {"id": "123456", "path": "acme/api"},   // when the event concerns a connected repository
    "channel": {"id": "C0123"}                             // when it concerns a Slack channel
  },
  "causation": {
    "principal": {"id": "...", "kind": "human", "handle": "ada", "member": true},  // null when unknown
    "external": {"provider": "github", "login": "ada"},   // who the source says acted, when it says
    "task_id": null, "extension": null, "workflow_instance_id": null, "event_id": null,
    "hops": 0
  },
  "headers": {"x-github-event": "pull_request"},          // allowlisted only
  "payload": { }                                           // verbatim from the source
}
```

- `causation.principal.kind` is `human`, `bree` or `extension`; `member` is false for someone the source names who isn't a member of the organization.
- `causation.extension` is the extension's name when one of its workflow instances caused the event (directly, or through a task it started). `hops` counts how many extension-caused steps led here.
- **Bree's own events** (`source: "bree"`):
  - `task.started`, `task.pull_request_opened` (plus `number`, `url`), `task.ended` (`status`: `idle`, `failed`, `cancelled` or `expired`; an expired task also has `reason`: `pull_request_closed` or `inactive`): the payload is the task (`id`, `title`, `status`, `repository`, `branch`, `pull_request`, `pull_request_url`, `result`). In the stream for anyone granted the repository; also delivered directly, as `kind: "task"`, to the workflow instance that started the task.
  - `agent_run.answered` (`run_id`, `name`, `answer`) and `agent_run.failed` (`run_id`, `name`, `error`), as `kind: "agent_run"`.
  - `wait.expired` (`wait`), `timer.fired` (`timer`), `workflow_instance.emitted` (`from`: `{type, key}`, `payload`).
  - `workflow_instance.idle` (`idle_since`, `idle_days`), as `kind: "idle"`: the final delivery to a workflow instance that has been idle for its period (see *Idle expiry*).
  - `slack.interaction`, as `kind: "interaction"`: `button`, `label`, `value`, `person` (`handle`, `name`, `member`, `slack_user`; null when they haven't linked Slack or aren't a member), `slack_user`, `channel`, `ts`, `intent` (`id`, `action`, `arguments`, `used`; null for a button without one), `confirmed`.
- **Slack messages** (`source: "slack"`, `type: "message"`, `action`: the subtype or null): the payload is Slack's message event. `resources.channel.id`, and `resources.thread`: `key` (`<channel>:<thread ts or ts>`, the natural workflow instance key), `ts`, and `extension` when an extension's workflow instance owns the thread. Only routed channels, owned threads and listened channels enter the stream.
- **Schedules** (`source: "schedule"`, `type`: the schedule's id; payload `schedule`, `at`), delivered as `kind: "event"` with `subscription: "schedule:<id>"`.

## Manifest: `POST /describe`

Request: `{"protocol": 2}`. Response:

```json
{
  "protocol": 2,
  "name": "review-loop",
  "sdk": {"name": "@breehq/extension", "version": "0.2.0"},
  "state_version": 1,
  "workflow_instances": [
    {
      "type": "pull_request",
      "idle_expiry_days": 90,       // optional, 1 to 365; the organization's default when absent
      "subscriptions": [
        {
          "id": "opened",
          "source": "github", "type": "pull_request", "actions": ["opened", "ready_for_review"],
          "where": {"pull_request.draft": false},
          "key": "pr:{repository.id}#{pull_request.number}",
          "start": true,
          "non_members": false
        },
        {
          "id": "review",
          "source": "github", "type": "pull_request_review", "actions": ["submitted"],
          "key": "pr:{repository.id}#{pull_request.number}"
        }
      ]
    }
  ],
  "schedules": [{"id": "weekly", "cron": "0 9 * * 1", "timezone": "America/Los_Angeles", "workflow_instance_type": "upkeep", "key": "upkeep"}],
  "tools": [
    {
      "name": "report_fixup", "description": "...", "input_schema": {},
      "scope": "provenance", "workflow_instance_type": "pull_request"
    }
  ],
  "connectors": [
    {
      "name": "linear",
      "secret": "linear-webhook",
      "verify": {
        "algorithm": "sha256", "encoding": "hex",
        "header": "linear-signature", "prefix": "",
        "signed": "{body}",              // or "{timestamp}.{body}"
        "timestamp_header": null, "tolerance_s": 300
      },
      "delivery_id": {"header": "linear-delivery"},  // or {"path": "webhookId"}
      "type": {"path": "type"}, "action": {"path": "action"},
      "max_bytes": 1048576
    }
  ],
  "hooks": [],
  "permissions": {
    "repositories": ["acme/api"],                  // or "all"
    "github": {"pull_requests": "write", "checks": "read", "contents": "read", "issues": "write", "statuses": "read", "merge": "write"},
    "tasks": {"start": true, "max_concurrent": 3},
    "agents": {"run": true, "max_concurrent": 2, "per_day": 200},
    "slack": {"post": ["C0123"], "dm": true, "listen": [], "route": []},
    "people": {"lookup": true},
    "secrets": [{"name": "linear-api", "hosts": ["api.linear.app"]}]
  }
}
```

### Conditions (`where`)
- A key is a dotted path into the payload; a key starting with `$` is a path into the envelope (`$causation.principal.kind`, `$resources.repository.path`). `[]` in a path means "any element": `pull_request.labels[].name`.
- A value is matched as:
  - a scalar: equal;
  - `{"in": [..]}`: equal to one of them;
  - `{"prefix": "refs/heads/"}`: a string starting with it;
  - `{"exists": true|false}`;
  - `{"contains": x}`: an array containing x (or, with `[]`, any element equal to x);
  - `{"not": <condition>}`.
- All conditions must hold. Nothing else exists: finer filtering is the handler's job.
- `$causation.extension: {"not": "$self"}` is the loop guard: not caused by this extension.

### Keys
- A key template interpolates `{path}` with the same path rules. A path through `[]` yields one key per element. A missing value yields no key, and the event isn't delivered for that subscription.
- Keys are per extension and workflow instance type. Prefer stable ids (`repository.id`) to names.

## Deliveries: `POST /handle`

```json
{
  "protocol": 2,
  "api": "https://core.example/ext/v1",
  "delivery": {
    "id": "...", "attempt": 3, "token": "...", "deadline_ms": 60000,
    "kind": "event",            // event | wait | timer | wait_expired | emitted | agent_run | task | interaction | installed | idle
    "subscription": "opened",   // for kind=event
    "wait": null,               // the wait's name, for kind=wait or wait_expired
    "timer": null,              // the timer's name, for kind=timer
    "replay": false             // true when this delivery has journaled calls from an earlier attempt
  },
  "extension": {"id": "...", "name": "review-loop", "version": "sha256:..."},
  "workflow_instance": {
    "id": "...", "type": "pull_request", "key": "pr:123456#42", "keys": ["pr:123456#42"],
    "new": false, "state": {}, "state_version": 1, "written_by": "sha256:..."
  },
  "event": { }                  // the event, as above; for timers, the synthetic timer.fired event
}
```

Response:

```json
{
  "state": {},                  // omitted or null: keep the current state
  "state_version": 1,
  "decline": false,             // for a new workflow instance: don't create it
  "waits": [
    {"name": "ci", "source": "github", "type": "check_suite", "actions": ["completed"],
     "match": {"check_suite.head_sha": "abc123"},   // at least one equality: the correlation
     "where": {},
     "deadline": "2026-12-13T09:00:00Z"}
  ],
  "cancel_waits": ["ci"],
  "timers": [{"name": "nudge", "at": "2026-12-13T09:00:00Z"}],
  "cancel_timers": ["nudge"],
  "done": false
}
```

- `kind` says why the workflow instance is called: `event` (a subscription matched, `subscription` names it; schedule ticks too, as `schedule:<id>` with an event of source `schedule`), `wait` (the named wait matched), `wait_expired` and `timer` (event types `wait.expired` and `timer.fired`), `emitted` (another workflow instance's `workflow_instances.emit`: event type `workflow_instance.emitted`, payload `from` and `payload`), `agent_run` (event type `agent_run.answered` with `run_id`, `name`, `answer`, or `agent_run.failed` with `error`).
- `kind: "idle"` is the final delivery before an idle workflow instance ends (event type `workflow_instance.idle`); see *Idle expiry*.
- A wait or timer with an existing name replaces it.
- A wait is matched from the delivery's event onward (by `seq`), so an event that arrived during the handler is still caught.
- When the workflow instance's lease has moved on (the deadline passed and another attempt began), the result is discarded.

### Idle expiry

- A workflow instance is **idle** while it has no pending delivery, no wait, no timer and no live lease, and isn't parked. It's idle from its last delivery (or from an owner unparking it).
- Its **period** is its type's `idle_expiry_days` from the manifest, 1 to 365, which an owner approves ("keeps idle pull_request workflow instances for 90 days"), or else the organization's default (`idle_expiry_days` in the extension settings, 30 unless an owner changed it).
- Once idle for its period, it gets **one** delivery of `kind: "idle"`, whose event is `{"source": "bree", "type": "workflow_instance.idle", "payload": {"idle_since": "...", "idle_days": 30}}`. Whichever node sees it first queues it, once.
- To stay, the handler returns a wait or a timer. Otherwise, once the result is applied and nothing else is queued for the workflow instance, it's **done**, with any state the handler returned. A failed idle delivery is retried and parks like any other. A handler may also return `done: true`.
- A worker without a handler for `idle` answers with an empty result, and the workflow instance ends.
- Done workflow instances are deleted 30 days after they're done.

### Ceilings

- Each extension may have at most `max_workflow_instances` live (not done) workflow instances, 10,000 by default, holding at most `max_state_bytes` of state in all, 100 MB by default. Owners change both per extension.
- At 100% of either, a starter that would create a workflow instance is refused: the event isn't delivered, and `workflow_instances.emit` with `create: true` answers `limited` with the reason. Existing workflow instances, and a schedule's own workflow instance, keep working. Owners are warned at 80%.

## Tool calls: `POST /tool`

```json
{
  "protocol": 2, "api": "...",
  "call": {"id": "...", "token": "...", "deadline_ms": 30000},
  "extension": {"id": "...", "name": "review-loop", "version": "..."},
  "tool": "report_fixup",
  "arguments": {},
  "caller": {"agent_id": "...", "kind": "task", "task_id": "..."},
  "workflow_instance": { }      // as in /handle, when the tool is provenance-scoped
}
```

Response: `{"result": "text or object", "state": {}}` or `{"error": "message"}`. A tool call isn't retried; its error goes to the agent.

## Actions: `POST <api>/<action>`

Headers: `bree-token: <token>` (and, from a hosted worker, the `Authorization` its egress gateway sets), and for actions that change something, `bree-call-seq: <n>`: the call's position among the handler's effect calls, from 1.

Response: `{"ok": true, "result": ...}` or `{"ok": false, "error": {"code": "...", "message": "..."}}`. Codes: `denied` (not declared or granted), `invalid`, `not_found`, `conflict`, `stale` (the lease moved on; stop), `unknown_outcome` (an earlier attempt sent this and never heard back: read current state), `nondeterministic` (this call differs from the one journaled at this position), `limited` (a budget or rate limit; `retry_after` given), `failed` (the effect failed; `status` and `body` for HTTP).

| Action | Effect | Arguments | Result |
|---|---|---|---|
| `github.request` | when not GET | `method`, `path` (`/repos/{owner}/{repo}/...`), `body`, `accept` | `status`, `headers`, `body` |
| `http.request` | when not GET | `method`, `url`, `headers`, `body`, `secret` | `status`, `headers`, `body` |
| `tasks.start` | yes | `repository`, `instructions`, `title`, `base`, `pull_request`, `environment`, `new`, `tools` (its provenance tools to offer) | `task` (`id`, `status`, `branch`, ...), or `queued` |
| `tasks.message` | yes | `task_id`, `text` | `task`; error `conflict` when the task was cancelled or expired (with `task`; start a new one on its branch to carry on) |
| `tasks.stop`, `tasks.cancel` | yes | `task_id` | |
| `tasks.get` | no | `task_id` | `task` |
| `agents.run` | yes | `name`, `instructions`, `context`, `model`, `tools`, `answer_schema`, `repository`, `ref`, `supersede` | `run_id` |
| `slack.post` | yes | `channel` or `thread` (`channel`, `ts`), `text`, `buttons`: [{`id`, `label`, `style`, `intent`: {`action`, `arguments`}}], `own_thread` | `channel`, `ts` |
| `slack.update` | yes | `channel`, `ts`, `text`, `buttons` | |
| `slack.dm` | yes | `person` (handle) or `slack_user`, `text`, `buttons` | `channel`, `ts` |
| `slack.handoff` | yes | `channel`, `ts`: a message that reached the extension | Bree's front agent takes the thread over from that message; the extension no longer owns it |
| `people.lookup` | no | `github_login`, `slack_user` or `handle` | `person`: `handle`, `name`, `github_login`, `slack_user`, `member` |
| `workflow_instances.emit` | yes | `type`, `key`, `payload`, `create` | |
| `keys.claim` | yes | `key` | `claimed` or error `conflict` |
| `keys.release` | yes | `key` | |
| `activity.publish` | yes | `text`, `data` | |
| `log` | no | `level`, `message`, `data` | |

- `github.request` uses an installation token narrowed to the request's repository and the extension's GitHub permissions. Only `/repos/{owner}/{repo}/...` of granted, connected repositories. Writes are limited to pull requests (and their reviews, comments, reviewers), issues (comments, labels, assignees, reactions), check runs, statuses, and, with `merge: write`, `PUT .../pulls/{n}/merge`. GraphQL, git data, contents writes and repository administration are refused.
- `http.request` needs two grants: the extension's permissions name the secret and the host, and the secret's own grant has an egress rule for the host with `extensions` in its `for`, which says how it's sent (a header with a prefix, or basic auth). The host is resolved once and must be public; the request is pinned to that address; no redirects; answers are capped at 1 MB.
- `slack.post` needs the channel in `permissions.slack.post`, except in a thread the extension owns (`own_thread`) or started with its own post (a direct message included): replying there needs no grant.
- `slack.post` with `own_thread` works for a thread the extension started (a top-level post, or a reply in a thread it posted), or in a channel it may listen to or route.
- Effects that reach people or other systems are refused with `limited` once an event is 8 extension-caused steps from anything a person did. A workflow instance that handles more than 300 deliveries in 10 minutes parks.
- A call refused before it was sent, or that didn't reach the other side (unreachable, 429, 502, 503, 504), isn't journaled: a retry sends it again. Anything else is, and a retry gets the same answer.
- `github.request` and `http.request` answer `ok` only for a 2xx; any other status is `failed`, with `status` and `body`, so a refused write can't pass for success.
- `people.lookup` answers `not_found` when no member matches.
- GitHub permissions: `pull_requests`, `issues`, `checks`, `statuses` (`read` or `write`), `contents`, `actions`, `metadata` (`read`), `merge` (`write`: merging pull requests).
- An effect with `as: "person"` is allowed only during a delivery for an interaction whose intent names this exact action and arguments.

## Hosted workers

An organization's extensions repository is built by Bree ([ADR 0030](decisions/0030-extensions.md)) in an environment that defines a command service named `extension-worker` with a `port`. It serves the repository's extensions on localhost:

- `GET /` answers `{"protocol": 2, "extensions": ["<name>", ...]}`;
- `POST /<name>/describe`, `/<name>/handle` and `/<name>/tool` are the calls above, for one extension.

The core starts it with `BREE_EXTENSION=<name>` in each extension's own sandbox, where it must load that extension alone, and without it in a throwaway sandbox with no network, to list and describe them. `bree-extension host` implements this.
