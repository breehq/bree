# Environment definitions (`.bree/environments/*.yml`), v0

An environment definition describes a workspace: how to build it, which services run in it, and how they're seeded. Decisions and reasons are in [ADR 0016](../decisions/0016-environment-builds.md) and, for services from images, [ADR 0021](../decisions/0021-image-services.md). This page is the format.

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

  postgres-client:
    run: apt-get update && apt-get install -y postgresql-client-17

  gems:
    needs: [ruby]
    run: bundle install
    inputs: [Gemfile, Gemfile.lock]
    caches:
      bundler: /usr/local/bundle/cache

services:
  db:
    image: postgres:17@sha256:<digest>
    env: {POSTGRES_HOST_AUTH_METHOD: trust}
    capabilities: [CHOWN, DAC_OVERRIDE, FOWNER, SETUID, SETGID]
    ready: pg_isready -h 127.0.0.1

  assets:
    run: bin/vite dev
    port: 3036

warm:
  needs: [gems, postgres-client]
  services: [assets]
  run: bin/rails db:prepare && bin/rails db:seed
  inputs: [db/**, config/database.yml, Gemfile, Gemfile.lock, app/models/**]

workspace:
  resources: {cpu: 2, memory: 4Gi}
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

**Environment digest.** A whole build is keyed too ([ADR 0022](../decisions/0022-agents-change-their-environment.md)): by the definition's text, the files any step's or the warm stage's `inputs` match (exclusions aside), the agent layer and the builder's rules. A commit with the same digest as a built one reuses that build, so a commit that changes only files outside the inputs doesn't build. Name every file a step reads in its `inputs`: a file read without being named won't trigger a build when it changes.

### Services

A service is long-running: a command run in the workspace (`run`), or a container from its own image beside it (`image`). Give one or the other.

| Field | For | Meaning |
|---|---|---|
| `run` | command services | Starts the service in the foreground, in the workspace. |
| `image` | image services | The service's image, pinned by digest (`name@sha256:…`). It runs with its own entrypoint, user and working directory. |
| `command` | image services | Replaces the image's entrypoint and command, as in Kubernetes. |
| `args` | image services | Replaces the image's command (its arguments). |
| `capabilities` | image services | Linux capabilities the container needs beyond Substrate's defaults. Official images' entrypoints often need `CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `SETUID` and `SETGID`. |
| `env` | both | Variables for the service. |
| `ready` | both | A command, run in the workspace, that exits 0 once the service is ready. |
| `port` | both | A port on localhost that accepts connections once the service is ready. |

Every service needs `ready`, `port` or both. Readiness is polled for up to 2 minutes.

**Image services run with every workspace.** They start when the workspace does, beside it in the same sandbox, and the workspace reaches them on localhost (not through Unix sockets: the containers share a network, not files). A build with an image service is always warmed: the warm stage waits for every image service to be ready before its snapshot. If one stops first, the build fails and names it; the usual cause is a missing capability, and the service's output is in the logs.

**Images come from Bree's registry.** At build time the builder copies each service's image, for the workers' platform, into the organization's registry, and workspaces pull the copy. The image must be public until private registries are supported.

**Capabilities** a service or the workspace may add are those Substrate accepts: `AUDIT_WRITE`, `CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `FSETID`, `KILL`, `NET_BIND_SERVICE`, `SETFCAP`, `SETGID`, `SETPCAP`, `SETUID` and `SYS_CHROOT`. Images that need more, such as `SYS_ADMIN` or privileged mode, can't run.

### Warm

The warm stage turns the built image into a running, seeded workspace:
1. It starts the command services it lists in a sandbox; image services start with the sandbox.
2. It waits until each of those, and every image service, is ready.
3. It runs its command.
4. It takes a snapshot.

Workspaces fork from that snapshot with the services running.

| Field | Required | Meaning |
|---|---|---|
| `needs` | no | Steps whose layers the warm stage needs. Default: all of them. |
| `services` | no | Command services to start before `run`, and to keep running in the snapshot. Image services always run, and the warm stage always waits for them. |
| `run` | no | Migrations, seeds, or anything else that should be done once per build. A shell script, run with `sh -e` in `/workspace`. |
| `inputs` | no | Files the warm stage reads, as for steps. Together with the image, they key the snapshot. |

### Workspace

| Field | Meaning |
|---|---|
| `resources` | `cpu` (cores) and `memory` (`Mi`, `Gi`). Default: the install's. |
| `capabilities` | Linux capabilities the workspace's processes, command services included, need beyond Substrate's defaults, for example `CHOWN` and `SETUID` for PostgreSQL's setup. |

## Secrets

Definitions never contain secrets, and steps never receive them. A step that needs a credential, such as a private package registry, reaches it through the egress gateway, which injects the organization's credential into matching requests. See ADR 0012.

## Validation

`bree environments validate` sends the definitions in `.bree/environments/` to the API, which checks them with the builder's parser, the same one builds use. It reports:
- unknown fields;
- a `base` or a service's `image` that isn't pinned by digest;
- a service with both `run` and `image`, neither, or no way to tell it's ready;
- capabilities Substrate doesn't accept;
- missing or cyclic `needs`;
- services named by `warm` that aren't defined.
