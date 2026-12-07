# Bree

**AI agents for serious engineering work, done as a team.**

Bree gives a team's agents what real engineering needs: the full application
environment to work in, built fast and the same way every time; workspaces
that survive idle hours, restarts and moves; and security boundaries strict
enough for compliance. A task starts in a running copy of the app, with the
database seeded and the dev server up, works on a branch, and opens a pull
request as the person who asked.

The team shares one Bree. Anyone can hand it work, from the CLI or Slack, and
anyone can follow the work and steer it. Skills, tools and policies are
set up once for the whole organization.

> Bree is the town where every road meets, and everyone ends up in the same common room.

## Why Bree

Starting an agent in the cloud is the easy part. The hard parts are the ones
engineering teams already care about:

- Can the agent run the real application, with its services and data, or is
  it guessing from source?
- Is its environment reproducible, and fast to get, or does each task pay for
  a cold setup?
- Does its work survive a long-running task, an idle night or a restart?
- Can it act without holding credentials, as the right person, inside rules
  the company sets and an auditor can check?

Bree is built around those questions.

## What makes Bree different

### The environment is code

Agents are only as useful as the environment they run in. An agent that can't
boot the app, run the tests or query a seeded database is guessing. Bree's
answer is a declarative definition, checked into the repository, of
everything an application needs:

```yaml
# .bree/environments/web.yml
version: 1
base: ruby:3.3@sha256:<digest>

env:
  DATABASE_URL: postgres://postgres@localhost:5432/app_development

steps:
  gems:
    run: bundle install
    inputs: [Gemfile, Gemfile.lock]
    tool-cache: gems

  # Each sees the whole app, but reruns only when its keyed files change.
  schema:
    needs: [gems]
    services: [postgres]
    inputs:
      - {path: "**", key: false}
      - db/schema.rb
      - db/migrate
    run: bin/rails db:create db:schema:load

  # Builds on schema's data: a new migration reseeds, a code change doesn't.
  seed:
    needs: [schema]
    services: [postgres]
    inputs:
      - {path: "**", key: false}
      - db/seeds.rb
      - db/seeds
    run: bin/rails db:seed

services:
  postgres:
    image: postgres:17@sha256:<digest>
    env: {POSTGRES_HOST_AUTH_METHOD: trust}
    # What a step changes here is a layer, cached with that step: the seeded
    # database is reused until seed reruns, and workspaces start from it.
    data: /var/lib/postgresql/data
    port: 5432

# The snapshot has Rails running in the workspace. It reloads app code as the
# agent edits it; what it reads only at boot is keyed.
warm:
  inputs:
    - {path: "**", key: false}
    - Gemfile.lock
    - config/**
  run: |
    bin/rails server -p 3000 > log/server.log 2>&1 &
    until curl -sf localhost:3000/up > /dev/null; do sleep 1; done
```

From that definition, Bree:

- **Builds** the environment as a graph of steps with
  [`bree-builder`](https://github.com/breehq/bree-builder), Bree's own OCI build system, on
  executors that scale to zero.
- **Caches at every level,** so a change rebuilds only what it touches:
  - **Steps are keyed by content:** their definition, the base image, their
    keyed inputs and the bytes their parents produced. The same key is never
    built twice.
  - **Keys follow content, not history.** A parent that reruns and produces
    the same files leaves its children cached.
  - **Tool caches** let a step that does rerun start from its last result, so
    `bundle install` or `npm ci` only does what changed.
  - **Service data is cached too.** A database is migrated and seeded once,
    captured after a clean shutdown, and started on that data by later steps.
  - **Whole environments are keyed.** A commit that only changes code reuses
    the last build of its digest, and builds with the same image reuse its
    warm snapshot.
  - **Sources upload by content,** so only new files are sent, and a build
    can run from uncommitted changes.
  - **Every rerun says why** (`[bree] runs because …`), and you can force one
    when you need to.
- **Runs services** such as Postgres from pinned images.
- **Warms it.** The warm stage starts the app's servers, then Bree snapshots
  the whole sandbox with its processes running. Every task forks from that
  snapshot, so it starts with the database up and the dev server serving,
  instead of a cold boot.
- **Keeps it current.** When `main` moves, a fresh snapshot builds in the
  background, one at a time, so nobody waits for one. A task checks out its
  own commit on top, and servers that reload files follow along.
- **Lets agents change it.** An agent can edit the definition, build the
  result and move its work into the new environment.

Builds never see a credential: secrets are added at the egress proxy, or
mounted only for trusted builds of the default branch.

### Durable workspaces

Bree runs agents on [Agent Substrate](https://github.com/agent-substrate/substrate),
Google's open-source runtime for sandboxed agents on Kubernetes. Every agent
gets its own sandbox, isolated with gVisor or a microVM; Bree's sandbox
images and worker pools are in [`bree-substrate`](https://github.com/breehq/bree-substrate). When an
agent goes idle, the whole sandbox is checkpointed to object storage,
processes included, and resumes on any free worker when there's more to do:
in well under a second on the same node. The
[runner](https://github.com/breehq/bree-runner) keeps a durable log of every
message between Bree and the agent, so a session picks up where it left off
after a cold boot. An agent that changes its environment moves into the new
build with its session, its branch and its uncommitted work.

### Credentials never enter the sandbox

Agents run with a shell and a file system, and they never hold a token, key or
secret. Not even git credentials. Every byte leaving a sandbox goes through an
egress gateway that denies by default, and every effect on the world goes
through a gateway Bree controls:

- **Git:** a workspace's `origin` is Bree's
  [git gateway](https://github.com/breehq/bree-egress), not GitHub. The
  gateway checks each fetch and push with the core, then pushes as the person
  the agent acts for, only to the branches the repository allows.
- **Tools:** Bree's MCP gateway, in the [core](https://github.com/breehq/bree-core), serves its tools under one policy and audit
  trail. It knows which sandbox is calling because the egress gateway adds a
  token Substrate minted for that sandbox, which the sandbox never sees.
- **Model APIs and package registries:** the harness holds a placeholder, and
  the egress gateway swaps in the real key on the way out.

Substrate's egress gateway gets each credential from
[`bree-egress`](https://github.com/breehq/bree-egress), which asks the core, per request, for the
person the work is for. A sandbox that's compromised has nothing to steal.

### Rules live in code, not prompts

Models reason well and follow procedures poorly. So Bree lets them reason and
enforces rules at boundaries a model can't talk its way past: the gateways,
the egress proxy and the sandbox. Prompts guide; they never enforce.

### Bree acts as the person who asked

A comment it posts or a PR it opens is attributed to that person and limited
to what that person may do. Autonomous work runs under Bree's own identity,
with its own limited permissions.

### Fail closed, audit everything

Unknown means deny, and a denial is visible to the humans involved. Every tool
call, egress decision, approval and configuration change is audited and
attributed. Every important event is a structured log line that people and
agents can query. Each organization's data is isolated by Postgres row-level
security, not only by application code.

### Agent-first, CLI first

Every capability is a domain function exposed through the HTTP API and MCP,
so an agent can do anything a person can, setup included. The
[CLI](https://github.com/breehq/bree-cli) is the first human interface; a web UI is one more client, never the place a feature
lives.

### Any harness

Agents run Claude Code or Codex over the Agent Client Protocol, as equals.
Harness-specific code lives in the [runner](https://github.com/breehq/bree-runner), and the
[core](https://github.com/breehq/bree-core) never calls a model.

## Where Bree works

- **CLI and API:** every capability, for people and agents alike.
- **Slack:** where the team talks to Bree, and where it reports back.
- **GitHub:** pull requests, reviews and checks.
- **Linear:** where intent becomes tracked work.
- **Jira:** the same, for teams that track work there.

A surface is an adapter, not a new product.

## Architecture

```
 Slack ──┐
 GitHub ─┤                    ┌──────────── Agent Substrate (Kubernetes) ────────────┐
 Linear ─┼─▶ Core ───────────▶│  Runner ──ACP──▶ Claude Code or Codex                 │
 Jira ───┤   identity, intent,│  one sandbox per workspace, suspended when idle       │
 CLI ────┤   policy, approvals│        │                                              │
 MCP ────┘   audit, gateways  │        └── all traffic ──▶ egress gateway (deny by    │
               │              │                            default, adds credentials) │
               └─▶ Builder ──▶│  environment images and warm snapshots                │
                              └───────────────────────────────────────────────────────┘
```

| Repository | What it is |
|---|---|
| [`bree-core`](https://github.com/breehq/bree-core) | Elixir/Phoenix control plane: ingress, identity, intent, policy, gateways, API and MCP |
| [`bree-runner`](https://github.com/breehq/bree-runner) | The process in each sandbox that drives the harness over ACP |
| [`bree-builder`](https://github.com/breehq/bree-builder) | Builds environments from `.bree/` definitions |
| [`bree-egress`](https://github.com/breehq/bree-egress) | Credentials for Substrate's egress gateway, and the git gateway |
| [`bree-substrate`](https://github.com/breehq/bree-substrate) | Bree's Agent Substrate setup: worker pools, sandbox network policy, sandbox images |
| [`bree-cli`](https://github.com/breehq/bree-cli) | The `bree` CLI |
| [`bree-infra`](https://github.com/breehq/bree-infra) | How Bree is installed: the release manifest, the Helm chart, the one-node appliance |

## Decisions

Every significant choice is recorded as an [architecture decision](docs/decisions/),
with its context and consequences. For example:

- [Credentials never enter the sandbox](docs/decisions/0003-credentials-never-in-sandbox.md)
- [Environments are built from `.bree/` definitions](docs/decisions/0016-environment-builds.md)
- [Workspaces start from a current snapshot, without waiting](docs/decisions/0026-current-snapshots.md)

## Getting started

To run Bree, install it on Kubernetes with [`bree-infra`](https://github.com/breehq/bree-infra):
[Setting up Bree from scratch](https://github.com/breehq/bree-infra/blob/main/docs/setup.md)
goes from a fresh machine to a working install.

To work on Bree: this is the **home repo**: it holds the docs and decisions, and brings the
project repos together.

```bash
git clone https://github.com/breehq/bree && cd bree
bin/bootstrap   # clone every project in config/repos.yml
bin/doctor      # check tools, auth and repos
bin/sync        # fast-forward clean default branches
bin/dev up      # local kind cluster running Agent Substrate
bin/dev smoke   # build an environment and run a task end to end
```

## Learn more

- [Vision](docs/vision.md): the problem, the customer and the values
- [Architecture](docs/architecture.md): the system and its rules
- [Environment definitions](docs/reference/environment-definitions.md): the `.bree/` reference
- [Deferred](docs/deferred.md): what we've put off, and why
- [Working in these repos](AGENTS.md)
