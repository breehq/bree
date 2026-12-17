# AGENTS.md

Instructions for coding agents (and humans) working in this repository.

## What this is

Bree is a multiplayer AI agent that a company owns and its team builds
together. It lives in Slack, GitHub and Linear. Read these before changing
anything substantial:

- [docs/vision.md](docs/vision.md): the problem, the customer and the values
- [docs/architecture.md](docs/architecture.md): the system and its rules
- [docs/decisions/](docs/decisions/): accepted decisions (ADRs)
- [docs/deferred.md](docs/deferred.md): what we've put off, and what should
  make us pick it up

## Layout: a home repo

This repo is the **home repo**. Each project is its own repository, cloned
into a gitignored directory here:

- `core/` → `breehq/bree-core`: Elixir/Phoenix control plane: ingress,
  identity, intent, sessions, policy, gateways, API, MCP and the web UI
- `runner/` → `breehq/bree-runner`: the process inside each agent session
  that drives Claude Code or Codex over ACP
- `substrate/` → `breehq/bree-substrate`: Agent Substrate on Kubernetes,
  worker pools, sandbox network policy and the sandbox images
- `egress/` → `breehq/bree-egress`: the credential provider for Substrate's
  egress gateway, and the git gateway (ADR 0017)
- `cli/` → `breehq/bree-cli`: the Go CLI, Bree's first human interface
  (ADR 0010)
- `builder/` → `breehq/bree-builder`: builds environments from `.bree/`
  definitions on executor pods it creates (ADRs 0016, 0023)
- `infra/` → `breehq/bree-infra`: how Bree is installed: the release manifest,
  the Helm package, the one-node appliance and cloud modules (ADR 0029)
- `extensions/` → `breehq/bree-extensions`: the extensions SDK
  (`@breehq/extension`, `@breehq/github`), reference extensions and the template
  for an organization's extensions repository (ADR 0030)
- `docs/`: vision, architecture and decisions, for the whole system
- `config/repos.yml`: the manifest of project repos, all public.
  `config/repos.local.yml` (optional, gitignored, same format) adds repos for
  one checkout, such as private ones
- `bin/`: `bootstrap` (clone what's missing), `sync` (fast-forward clean
  default branches), `doctor` (check tools, auth and repos), `dev` (the
  local cluster)
- `dev/`: the local dev cluster definition. `.dev/` holds its gitignored state

### Dev cluster

`bin/dev up` creates a kind cluster (`kind-bree-dev`) running Agent Substrate,
at the version pinned in `dev/substrate.env`. It is safe to re-run.
`bin/dev status`, `bin/dev kubectl …` and `bin/dev ate …` target that cluster,
and `bin/dev down` deletes it.

Every pod's logs, Substrate's included, are collected into VictoriaLogs, and
so are a locally run core's (`service:bree-core`, shipped by `bin/dev core`).
Query them with `bin/dev logs '<LogsQL>' [limit]` (one JSON object per line):
`bin/dev logs '"ate.actor.name":f-abc123 _time:15m'`,
`bin/dev logs 'service:bree-core build_id:<id>'`, or
`bin/dev logs 'k8s.namespace.name:bree-system error | limit 20'`. Look there first
when something fails; see [ADR 0015](docs/decisions/0015-observability.md). Substrate's source for the pinned version is
in `.dev/substrate-<version>/`: read its `docs/` before guessing how
something works.

`bin/dev up` builds everything a fresh cluster needs, the sandbox image and
agent layer included. The kind registry requires credentials (`.dev/registry/`):
`bin/dev registry-auth` logs Docker in and gives the cluster's nodes and
Bree's components the Secret `bree-system/bree-registry`. After it, `bin/dev core`, then run the core.

The core always runs as at least two nodes, so a bug that needs more than one
can't hide. `bin/dev core-node 1` and `bin/dev core-node 2`, each in its own
terminal, run nodes on ports 4100 and 4200 (webhooks on the next port up),
named `core1@127.0.0.1` and `core2@127.0.0.1` and clustered through
`BREE_CLUSTER_NODES` and `~/.erlang.cookie`. Node 2 builds in
`core/_build/node2`. While a node runs, `core.bree-dev.svc` has an endpoint for
it, so sandboxes' and gateways' calls land on every node. Both share
`BREE_PUBLIC_URL` and `BREE_WEBHOOK_URL`, taken from the environment and kept
in `.dev/core.env`. Log lines carry their `node`.

With a CLI
signed in as an owner of the `smoke` organization, `bin/dev smoke` checks the
task path end to end: it builds the `demo` environment of a connected
repository (`breehq/demo`: Postgres from its official image, seeded in
a cached step that keeps its data, and a web server rendering a page from it), asks Bree for a
task there that fetches that page, then steers the task directly and starts
one without a conversation. It refuses to run unless two or more nodes are
ready and see each other, sends its API calls round robin across them through
`dev/core-proxy` (the CLI's `BREE_SERVER`), and ends by listing which node
claimed each coordinator. `bin/dev smoke --check` stops after those checks.
Run it after changes that touch builds, sandboxes or the core's orchestration.

Slack ([ADR 0024](docs/decisions/0024-slack.md)) is tested in the
`bree-bot-dev` workspace: `bree slack app create` with an app configuration
token, then `bree slack connect` and `bree slack link`. Slack delivers events
to `BREE_WEBHOOK_URL`, and its OAuth redirects go to `BREE_PUBLIC_URL`, which
must be HTTPS.

MCP servers ([ADR 0018](docs/decisions/0018-mcp.md)) are tested against the
core's test server (`core/test/support/test_mcp_server.ex`, also what ExUnit
uses): tools `echo`, `add`, `slow`, `injection`, `whoami`, `big` and `fail`,
2026-07-28 and the older handshake, and an OAuth 2.1 server with PKCE and
dynamic registration. Run it next to the dev cluster from `core/`:
`nix develop -c mix run --no-start dev/test_mcp.exs --port 4310 --auth oauth`
(or `--auth none`, `--auth bearer:TOKEN`; it listens on `0.0.0.0` with
`--ip 0.0.0.0`, which reaches it from the cluster as `10.42.0.2:4310`). The
core calls MCP servers itself, so register it by a URL the core reaches:
`bree mcp add test --url http://127.0.0.1:4310/mcp --auth person`, then
`bree mcp link test` (its authorize page signs you in as `alice`; add
`&user=<name>` to be someone else). Plain HTTP and private addresses are
allowed in dev config only. For `--auth bearer:TOKEN`, set the token as an
organization secret and add with `--auth secret --secret <name>`.

### Working across repos

1. **Know which repo you're in.** `cd` into the project before running `git`.
   Commits and PRs go to that project's origin, never to the home repo.
2. **The manifest is the list.** To add or remove a project, edit
   `config/repos.yml` and `.gitignore` together (for a local one,
   `config/repos.local.yml` and `.git/info/exclude`), and never hardcode project
   paths in scripts. `bin/doctor` checks that every path is ignored.
3. **Cross-repo changes ship as linked PRs**, one per repo, each linking the
   others. A protocol change between the core and the runner must keep a
   compatible version range (see the architecture doc).
4. **"Update all the things"** means: for each manifest repo, in parallel,
   fast-forward it if it's clean and on its default branch. Otherwise leave it
   alone and report the branch or the dirty state. Never stash, reset or
   rebase without asking. `bin/sync` does exactly this.

## Rules

Don't break these. If one seems wrong, propose a new ADR and don't work around
the rule.

1. **No agent in the core.** No LLM calls or agent loops in `bree-core`. Agent
   work runs on the substrate, behind ACP.
2. **No credentials in the sandbox.** Nothing that runs in a session may
   receive a token, key or secret. Effects go through the tool gateway (MCP)
   or the egress gateway, which inject credentials themselves.
3. **Rules in code.** Never use a prompt or a harness hook to enforce a rule.
   Enforce it in the core, the gateways or the sandbox configuration.
4. **Fail closed, fail loudly.** Unknown means deny. Never swallow an error
   to keep going. Surface it to the humans involved.
5. **Organization scope.** Every tenant-owned table has `org_id`. Never query
   across organizations in domain code. IDs are UUIDv7.
6. **Agent-first, CLI first.** Every new capability is a domain function
   exposed through the HTTP API and the platform MCP, and usable from the CLI
   before any web UI. A web UI calls the same function. Never ship a UI-only
   feature.
7. **Harness parity.** Anything that works with Claude Code works with Codex.
   Harness-specific code lives in `bree-runner`, never in `bree-core`.
8. **Audit everything that acts.** Every tool call, egress decision, approval
   and configuration change writes an audit event attributed to a principal.
9. **Make it observable.** Log important events as structured JSON with their
   correlation keys (org, agent, run, sandbox, trace), never secrets. Agents
   debug Bree by querying logs, so a feature isn't done until it's queryable
   ([ADR 0015](docs/decisions/0015-observability.md)).

## Scaling posture

Build for today's scale, without closing off tomorrow's. Before adding
infrastructure, check the stage table in
[docs/architecture.md](docs/architecture.md#scaling). Don't add stage 2 or 3
machinery without a measured reason, and don't make a change that would make
stage 3 (cells) harder.

## Code style

- Comments are rare, short and declarative. Add one only for a constraint or a
  non-obvious *why*. No history, no ticket references, no debugging stories:
  those belong in commit messages and PR descriptions.
- Keep docs current. When a change alters the architecture, update
  `docs/architecture.md` or add an ADR in the same PR.

## Prior art

Lessons from earlier systems are welcome. Their code, prompts, names and
internal details are not. Describe any lesson generically.
