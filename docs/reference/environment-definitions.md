# Environment definitions (`.bree/environments/*.yml`), v0

An environment definition describes a workspace: how to build it, which services run in it, and how they're seeded. Decisions and reasons are in [ADR 0016](../decisions/0016-environment-builds.md). This page is the format.

## Layout

```
.bree/
  environments/
    web.yml        # the environment "web"
    api.yml        # the environment "api"
```

- **Names.** An environment's name is its file name without `.yml`: lowercase letters, digits and dashes, up to 40 characters.
- **Paths.** Paths in a definition are relative to the repository root. That's the directory holding `.bree/`.
- **Other files.** Files elsewhere in `.bree/` are reserved for other Bree configuration.

## Example

```yaml
# .bree/environments/web.yml
version: 0
base: ubuntu:24.04@sha256:<digest>

env:
  LANG: C.UTF-8

steps:
  ruby:
    run: bin/install-ruby
    inputs: [.ruby-version, bin/install-ruby]

  postgres:
    run: apt-get update && apt-get install -y postgresql-17

  gems:
    needs: [ruby]
    run: bundle install
    inputs: [Gemfile, Gemfile.lock]
    caches:
      bundler: /usr/local/bundle/cache

services:
  db:
    run: pg_ctlcluster 17 main start --foreground
    ready: pg_isready -h 127.0.0.1

warm:
  needs: [gems, postgres]
  services: [db]
  run: bin/rails db:prepare && bin/rails db:seed
  inputs: [db/**, config/database.yml, Gemfile, Gemfile.lock, app/models/**]

workspace:
  resources: {cpu: 2, memory: 4Gi}
  capabilities: [CHOWN, SETUID, SETGID, DAC_OVERRIDE, FOWNER]
```

## Fields

### Top level

| Field | Required | Meaning |
|---|---|---|
| `version` | yes | The format version: `0`. |
| `base` | yes | The image every step starts from. Must be pinned by digest (`name@sha256:…`). |
| `env` | no | Environment variables for every step, the warm stage and the workspace. Never secrets: see [Secrets](#secrets). |
| `steps` | yes | The build graph: a map from step name to [step](#steps). |
| `services` | no | Long-running processes: a map from service name to [service](#services). |
| `warm` | no | The [warm stage](#warm). Without it, workspaces start from the image with nothing running. |
| `workspace` | no | What a running workspace needs from Substrate: see [workspace](#workspace). |

### Steps

A step runs a command on the base image merged with the layers of the steps it `needs`, in the order listed (later wins). Its working directory is `/workspace`, holding **only** its declared `inputs`. Its output layer is everything it changed outside `/workspace`.

| Field | Required | Meaning |
|---|---|---|
| `run` | yes | A shell script, run with `sh -e`: it stops at the first command that fails. |
| `needs` | no | Steps whose layers this step builds on. The graph must be acyclic. |
| `inputs` | no | Globs (`*`, `**`, `{a,b}`, a leading `!` to exclude; later patterns win) naming the files the step reads. Matched against the source tree. A directory matches recursively. |
| `env` | no | Variables for this step only, added to the top-level `env`. |
| `caches` | no | Tool caches: a map from cache name to an absolute path mounted read-write. Not part of the key or the layer; written only by trusted builds. |
| `network` | no | `true` (the default) or `false`. With `true` the step reaches the network through the egress gateway under the organization's policy, and isn't hermetic: pin what you fetch. |
| `timeout` | no | A duration such as `10m`. Default `30m`. |

**Cache key.** A step's key is a digest of:
- its own fields;
- the base digest;
- the content of its inputs;
- the content of its parents' layers.

A step with the same key isn't rerun: its layer is reused.

### Services

| Field | Required | Meaning |
|---|---|---|
| `run` | yes | Starts the service in the foreground. |
| `ready` | yes | A command that exits 0 once the service is ready. It's polled for up to 2 minutes. |
| `env` | no | Variables for the service. |

### Warm

The warm stage turns the built image into a running, seeded workspace:
1. It starts the listed services in a sandbox.
2. It waits until each is ready.
3. It runs its command.
4. It takes a snapshot.

Workspaces fork from that snapshot with the services running.

| Field | Required | Meaning |
|---|---|---|
| `needs` | no | Steps whose layers the warm stage needs. Default: all of them. |
| `services` | no | Services to start before `run`, and to keep running in the snapshot. |
| `run` | no | Migrations, seeds, or anything else that should be done once per build. A shell script, run with `sh -e` in `/workspace`. |
| `inputs` | no | Files the warm stage reads, as for steps. Together with the image, they key the snapshot. |

### Workspace

| Field | Meaning |
|---|---|
| `resources` | `cpu` (cores) and `memory` (`Mi`, `Gi`). Default: the install's. |
| `capabilities` | Linux capabilities the workspace's processes need beyond Substrate's defaults, for example `CHOWN` and `SETUID` for PostgreSQL's setup. |

## Secrets

Definitions never contain secrets, and steps never receive them. A step that needs a credential, such as a private package registry, reaches it through the egress gateway, which injects the organization's credential into matching requests. See ADR 0012.

## Validation

`bree environments validate` sends the definitions in `.bree/environments/` to the API, which checks them with the builder's parser, the same one builds use. It reports:
- unknown fields;
- a `base` that isn't pinned by digest;
- missing or cyclic `needs`;
- services named by `warm` that aren't defined.
