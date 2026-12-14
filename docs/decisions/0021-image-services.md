# 0021: Services from container images

**Status:** Accepted, 2026-11-27. Amends 0016 (environment definitions). Amended by 0025: images from private registries. Evidence: [spike 0008](../spikes/0008-service-containers.md).

## Context
- Teams describe their services as container images: a database, a cache, a queue, often in a `docker-compose.yml`. An environment could only run a service as a command in the workspace, so a team had to rewrite each one as install steps.
- Workspaces can't run Docker. Substrate accepts a fixed set of capabilities, without `SYS_ADMIN`, on both sandbox classes, so no container daemon runs in a sandbox.
- A sandbox can run several containers, each from its own image, like a Kubernetes pod. They share the sandbox's network namespace and its snapshots. Spike 0008 ran the official PostgreSQL image unmodified this way: reachable on localhost, carried by the golden snapshot, suspend and resume, and forks from a tag, with forks answering their first query in under half a second.

## Decision
- **A service is either a command or an image.** `run` runs a command in the workspace, as before. `image` runs a container from that image beside the workspace, in the same sandbox, with its own entrypoint, user and working directory. A definition gives one or the other.
- **An image service is defined by its image:** `image` (pinned by digest, like `base`), and optionally `command` and `args` (as in Kubernetes: `command` replaces the image's entrypoint and command), `env`, and `capabilities` from the list Substrate allows. Official images often need `CHOWN`, `FOWNER`, `SETUID`, `SETGID` and `DAC_OVERRIDE` for their entrypoints.
- **Every service says how to tell it's ready:** `ready`, a command run in the workspace that exits 0, or `port`, a port on localhost that accepts connections, or both.
- **Image services run with every workspace.** They start when the sandbox does, so a build with any image service is always warmed: the warm stage waits until each is ready (and starts the command services it names), then runs its command and takes the snapshot workspaces fork from. A service that stops before then fails the build, naming the service.
- **Workers pull every image from Bree's registry.** The builder copies each service's image, for the workers' platform, into the organization's repositories (`orgs/<org>/images/<source>`) and reports the copy's digest. The build's runtime names the copies, so a template depends only on images Bree holds.
- **Clients reach services over localhost.** The workspace and its services share a network namespace, not a process namespace or files: a Unix socket in a service's container isn't visible to the workspace.

## Consequences
- An environment can use the same images a team's `docker-compose.yml` names, unchanged. Reading `docker-compose.yml` itself is a translation into image services, and comes later.
- On gVisor, per-container resource limits are ignored: the sandbox's limits cover the workspace and all its services.
- A service's data lives in its container's file system, which the sandbox's snapshots carry. Volumes shared with the workspace aren't supported yet.
- Images that need capabilities outside Substrate's list, privileged mode or host mounts can't run.
- **Open:**
  - Pulling from private registries: the builder copies anonymously today.
  - Reading `docker-compose.yml`.
  - Volumes for image services, and sharing files with the workspace.
  - Start order between services.
