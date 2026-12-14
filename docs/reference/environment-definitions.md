# Environment definitions (`.bree/environments/*.yml`)

An environment definition describes a workspace: how to build it, which services run in it, and how they're seeded. Decisions and reasons are in [ADR 0016](../decisions/0016-environment-builds.md), [ADR 0021](../decisions/0021-image-services.md) for services from images, and [ADR 0023](../decisions/0023-build-executor.md) for steps with services.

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
version: 1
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
    tool-cache: gems

  # Seeds with the app, but reseeds only when the schema or seeds change.
  db:
    needs: [gems, postgres-client]
    services: [db]
    inputs:
      - path: "**"
        key: false
      - db
    run: bin/rails db:prepare && bin/rails db:seed

services:
  db:
    image: postgres:17@sha256:<digest>
    env: {POSTGRES_HOST_AUTH_METHOD: trust}
    data: /var/lib/postgresql/data
    port: 5432

  assets:
    run: bin/vite dev
    port: 3036

warm:
  needs: [db]
  services: [assets]

workspace:
  resources: {cpu: 2, memory: 4Gi}
```

## Fields

### Top level

| Field | Required | Meaning |
|---|---|---|
| `version` | yes | The format version: `1`. |
| `base` | yes | The image every step starts from. Must be pinned by digest (`name@sha256:…`). |
| `env` | no | Environment variables for every step, the warm stage and the workspace. Never secrets: see [Secrets](#secrets). |
| `steps` | yes | The build graph: a map from step name to [step](#steps). |
| `services` | no | Long-running processes: a map from service name to [service](#services). |
| `warm` | no | The [warm stage](#warm). Without it, workspaces start from the image with nothing running. |
| `workspace` | no | What a running workspace needs from Substrate: see [workspace](#workspace). |
| `network` | no | Hosts the environment's agents need beyond the organization's baseline: see [network for agents](#network-for-agents). |

### Steps

A step runs a command on the base image merged with the layers of the steps it `needs`, in the order listed (later wins). Its working directory is `/workspace`, holding **only** its declared `inputs`. Its output layer is everything it changed outside `/workspace`.

| Field | Required | Meaning |
|---|---|---|
| `run` | yes | A shell script, run with `sh -e`: it stops at the first command that fails. |
| `needs` | no | Steps whose layers this step builds on. The graph must be acyclic. |
| `inputs` | no | Globs (`*`, `**`, `{a,b}`, a leading `!` to exclude; later patterns win) naming the source files the step sees, under `/workspace`. A directory matches recursively. An entry can be `{path, key: false}`: the files are on disk but not in the key (below). |
| `env` | no | Variables for this step only, added to the top-level `env`. |
| `services` | no | Services to run beside the step while its command runs (below). |
| `outputs` | no | `exclude`: paths, relative to `/`, left out of the step's layer. `/tmp`, `/var/tmp` and `/run` always are. |
| `cache` | no | `false` runs the step every build; `{ttl: 7d}` uses a recorded result only while it's younger than that (`m`, `h` or `d`), for steps that fetch something that moves. Neither changes the key: a rerun that makes the same files leaves the step's children cached. |
| `resources` | no | `cpu` (cores) and `memory` (`Mi`, `Gi`) the step needs. It runs on an executor of that size, with those limits; steps without it get the install's default. Not part of the key. |
| `tool-cache` | no | A tool cache's name. A step that reruns starts from what it left the last time a trusted build ran it (below). |
| `network` | no | `true` (the default) or `false`. With `true` the step reaches public hosts on ports 80 and 443, through the executor's egress proxy under the build's egress policy, and isn't hermetic: pin what you fetch. With `false` it has loopback only, which its services share. |
| `timeout` | no | A duration such as `10m`. Default `1h`. |
| `secrets` | no | Names of the organization's secrets the step reads, each a file at `/run/secrets/<name>` for this step alone. Only default-branch builds receive them (see [Secrets](#secrets)). Their names and versions are in the key, never their values. |

**What a step sees.** The base image, the layers of every step it needs (directly or through other steps), and its own inputs under `/workspace`. It runs in a container of its own, as root, with its own network namespace.

**Cache key.** A step's key is a digest of:
- its own fields, and the services it runs (their images, settings and data);
- the base digest;
- the content of its keyed inputs;
- the content of its parents' layers.

A step with the same key isn't rerun: its layers are reused. A parent that reruns and produces the same files leaves its children cached. A result no build has used for 30 days is deleted (the install sets the period), and its step runs again the next time it's needed.

**Inputs outside the key.** `key: false` puts files on disk without putting them in the key. Patterns apply in order and the last one matching a file decides, so list the broad pattern first and the keyed ones after it, as the example does: the `db` step sees the whole repository and reruns only when `db/` changes. This is a bet the author makes: a change to an unkeyed file the step reads leaves a stale result until a keyed file changes or the build is forced.

**Services in steps.** A step's `services` start before its command, in the order listed, each waited for by its `ready` or `port`. They stop once the command has exited, gracefully: an image service gets its image's stop signal (Postgres's image asks for a fast shutdown), then 10 seconds, then SIGKILL. Only then is anything captured. Command services run in the step's container; image services run in their own, in the step's network namespace, reachable on localhost.

**Service data.** An image service with `data` keeps that directory. When a step runs the service, the directory starts from what the step's ancestors left there and its changes become a layer of their own. The workspace's service starts from the data of the steps `warm.needs` names. A step can't combine one service's data from two branches of the graph that don't build on each other.

**Tool caches.** A tool cache is an initial layer and up to three increments. A step that reruns starts from its cache's layers, so `bundle install` or `npm ci` only does what changed; its result keeps those layers below its own. Only builds of the repository's default branch write a cache, every build reads it, and a cache expires after 48 hours or once its increments run out, starting again from its initial layer. A tool cache never decides whether a step runs. An owner can evict one (`bree environments tool-caches evict <name>`) so the next trusted build starts it afresh; it's audited.

**Why a step ran.** A step that runs instead of using a recorded result says why in its log, as `[bree] runs because …`: the input files added, changed or removed, or which of its fields, services, base or parents' layers changed since it last ran in that environment; or that it was forced, isn't cached, or its result expired or was collected.

**Forcing a rerun.** `bree git repos build --rerun <step>` runs the steps named again instead of using their recorded results, and `--no-cache` runs every step; an agent's `build_environment` takes `rerun` and `no_cache` too. A forced step whose files come out the same leaves its children cached, since keys follow content. Forced builds are audited.

**Environment digest.** A whole build is keyed too ([ADR 0022](../decisions/0022-agents-change-their-environment.md)): by the definition's text, the files any step's or the warm stage's keyed `inputs` match (exclusions aside), the agent layer and the builder's rules. A commit with the same digest as a built one reuses that build, so a commit that changes only files outside the keyed inputs doesn't make a task wait (see [Serving the repository from warm](#serving-the-repository-from-warm)). Name every file a step reads in its `inputs`: a file read without being named won't trigger a build when it changes.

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
| `data` | image services | An absolute path in the service's container that steps running it keep (above). |

Every service needs `ready`, `port` or both. Readiness is polled for up to 2 minutes.

**Image services run with every workspace.** They start when the workspace does, beside it in the same sandbox, and the workspace reaches them on localhost (not through Unix sockets: the containers share a network, not files). A build with an image service is always warmed: the warm stage waits for every image service to be ready before its snapshot. If one stops first, the build fails and names it; the usual cause is a missing capability, and the service's output is in the logs.

**Images come from Bree's registry.** At build time the builder copies each service's image, for the workers' platform, into the organization's registry, and workspaces pull the copy. The image must be public until private registries are supported.

**Capabilities** a service or the workspace may add are those Substrate accepts: `AUDIT_WRITE`, `CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `FSETID`, `KILL`, `NET_BIND_SERVICE`, `SETFCAP`, `SETGID`, `SETPCAP`, `SETUID` and `SYS_CHROOT`. Images that need more, such as `SYS_ADMIN` or privileged mode, can't run.

### Warm

The warm stage turns the built image into a running workspace. Seeding belongs in steps; the warm stage's command usually starts the app the agent will work on:
1. It starts the command services it lists in a sandbox; image services start with the sandbox.
2. It waits until each of those, and every image service, is ready.
3. It runs its command.
4. It takes a snapshot.

Workspaces fork from that snapshot with the services running.

| Field | Required | Meaning |
|---|---|---|
| `needs` | no | Steps whose layers the warm stage needs. Default: all of them. |
| `services` | no | Command services to start before `run`, and to keep running in the snapshot. Image services always run, and the warm stage always waits for them. |
| `run` | no | Anything that should be done once per build, such as starting the app's dev server in the background. A shell script, run with `sh -e` in `/workspace`. |
| `inputs` | no | Files the warm stage reads, as for steps, in the image at `/workspace`. Keyed ones key the snapshot; `key: false` ones don't (below). |

**Serving the repository from warm.** A server started in warm can serve the repository's files when they're warm inputs: they're at `/workspace` in the snapshot, and a task's checkout writes its commit's files over them, removing those the commit doesn't have, so a server that reloads changed files follows the agent's edits. Mark the files it reloads `key: false` and key the ones it reads only at boot:

```yaml
warm:
  inputs:
    - {path: "**", key: false}
    - Gemfile.lock
    - config/**
  run: |
    bin/rails server -p 3000 > log/server.log 2>&1 &
    until curl -sf localhost:3000/up > /dev/null; do sleep 1; done
```

The app runs in the workspace, started by `run` in the background, not as a service: services are what the app depends on. A process `run` leaves running, with its output redirected, is in the snapshot.

A task starts from the newest ready build of its environment's digest, from whichever commit, and checks out its own commit on top, so changing an unkeyed file never makes a task wait. Each push to the default branch also builds a fresh snapshot in the background when the files warm holds changed, one at a time per environment ([ADR 0026](../decisions/0026-current-snapshots.md)). An unkeyed file a process reads without reloading is a bet, as for steps: it stays stale in workspaces until the next snapshot.

### Workspace

| Field | Meaning |
|---|---|
| `resources` | `cpu` (cores) and `memory` (`Mi`, `Gi`). Default: the install's. |
| `capabilities` | Linux capabilities the workspace's processes, command services included, need beyond Substrate's defaults, for example `CHOWN` and `SETUID` for PostgreSQL's setup. |

## Network for steps

A step's network is its own, and it never reaches another step, the executor, the cluster, or any private, loopback, link-local or reserved address. It resolves names through the cluster's DNS. Its connections to ports 80 and 443 go through the executor's egress proxy, which reads the host each is for (the TLS server name or the HTTP `Host`), checks it against the build's egress policy, and connects to an address it resolved itself. A refused connection is reported in the step's log. Other ports are closed unless the install opens them. The install sets the policy (`--step-egress`, any public host by default) and can allow specific internal addresses, such as a package mirror (`--step-allow`).

## Network for agents

An agent's sandbox reaches only what its egress policy allows ([ADR 0033](../decisions/0033-network-access.md)): Bree's own destinations, hosts of secrets granted to agents, the organization's baseline rules (by default the package registries, for task agents), and what its environment requests:

```yaml
network:
  allow:
    - hosts: [api.stripe.com, files.stripe.com]   # inspect, port 443
    - hosts: ["*.example-cdn.net"]
      mode: passthrough
    - hosts: [mirror.internal-ci.example.com]
      ports: [8080]
      mode: http
```

| Field | Meaning |
|---|---|
| `allow` | A list of rules. Up to 64. |
| `allow[].hosts` | Names (`api.example.com`), wildcards over one label (`*.example.com` matches `api.example.com`, not `example.com` or `a.b.example.com`), or `*`. Lowercase, up to 256. Names under `localhost`, `local`, `internal`, `svc`, `arpa`, `lan`, `home`, `corp` and `intranet`, IP addresses and single-label names are refused. |
| `allow[].ports` | Up to 16. Default 443, or 80 for `http`. |
| `allow[].mode` | `inspect` (default): HTTPS the egress gateway intercepts. `passthrough`: TLS forwarded by its server name, for clients that pin certificates or carry their own trust store. `http`: cleartext. |

Every host must be within the organization's **ceiling** (`bree network ceiling`), which is empty by default, even a host the baseline already allows. A host outside it fails validation and the build, and a task's sandbox isn't set up from a build whose request the ceiling no longer covers. Where the baseline or a secret already allows a host and port, theirs applies. The section is for agents' sandboxes: build steps and the warm stage don't use it.

## Secrets

Definitions never contain secrets. An owner stores them in Bree (`bree secrets set`), each with a grant saying what may use it ([ADR 0025](../decisions/0025-build-secrets.md)):

- **At egress** (`--egress-host --for builds`, with `--header` or `--username`): the executor's egress proxy adds the secret to steps' HTTPS requests to those hosts. Steps never see it, and definitions don't name it. Each step trusts a CA of its own, through `SSL_CERT_FILE`, `CURL_CA_BUNDLE`, `REQUESTS_CA_BUNDLE`, `GIT_SSL_CAINFO`, `PIP_CERT` and `NODE_EXTRA_CA_CERTS`; a tool that ignores them can't use the credential.
- **Mounted** (`--mount`): a step that lists it in `secrets` reads it from `/run/secrets/<name>`. Only builds of the repository's default branch that no task started receive it; any other build fails at that step unless it can reuse a recorded result, and an owner can approve it: `bree builds approve <build> --secret <name>`. A step that prints a mounted secret, or leaves it in its layer or a service's data, fails, and its result isn't kept.
- **For images** (`--registry`): the builder pulls base and service images from that registry with it.

A grant can limit a secret to some repositories (`--repository`), and egress and image secrets can go to builds of any branch or task (`--any-ref`). Logs mask every secret a step received. Every release, mount and use is audited.

## Validation

`bree environments validate` sends the definitions in `.bree/environments/` to the API, which checks them with the builder's parser, the same one builds use. It reports:
- unknown fields;
- a `base` or a service's `image` that isn't pinned by digest;
- a service with both `run` and `image`, neither, or no way to tell it's ready;
- capabilities Substrate doesn't accept;
- missing or cyclic `needs`;
- services named by `warm` or a step that aren't defined;
- `data` on a command service, or a relative `data` path;
- a `version` other than 1;
- `network` rules with malformed or refused hosts, ports outside 1 to 65535, or an unknown mode, and, from the core, hosts outside the organization's ceiling.
