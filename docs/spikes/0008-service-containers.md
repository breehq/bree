# Spike 0008: Services as containers from their own images

**Date:** 2026-11-27 · **Substrate:** v1.0.0, gVisor class · **Cluster:** as in [0001](0001-substrate-smoke.md) · **Code:** throwaway scripts that drove the core's own Substrate and runner clients; the template is below.

## Question
Teams describe their services as Docker images, often in a `docker-compose.yml`. A workspace can't run Docker: Substrate accepts only a fixed set of capabilities, without `SYS_ADMIN`, on both sandbox classes. But a sandbox can run several containers, each from its own image, like a Kubernetes pod.

Can an official image run unmodified as a sibling container of the workspace, reachable from it, and survive Substrate's golden snapshot, suspend and resume, and forks from a tag, the way our warm workspaces need?

## Setup
- One template, built from the install's sandbox spec like any environment build's, with two containers:
  - `sandbox`: the `demo` environment's built image (runner, `psql` client), unchanged.
  - `postgres`: the official `postgres:16` image (16.16, Debian), pushed to the dev registry and pinned by digest. Its own entrypoint and command, and `POSTGRES_HOST_AUTH_METHOD=trust`.
- Two variants of the `postgres` container: Substrate's default capabilities, and with `CHOWN`, `DAC_OVERRIDE`, `FOWNER`, `SETUID` and `SETGID` added (all on Substrate's allowed list).
- Checks ran through the runner's `/v1/exec` in the `sandbox` container.

```yaml
containers:
  - name: sandbox          # the environment's image and the runner, as today
    image: localhost:5001/orgs/<org>/environments/demo@sha256:…
  - name: postgres
    image: localhost:5001/postgres@sha256:d755a91a…
    env: [{name: POSTGRES_HOST_AUTH_METHOD, value: trust}]
    securityContext:
      capabilities: {add: [CHOWN, DAC_OVERRIDE, FOWNER, SETUID, SETGID]}
```

## Results

**With the default capabilities, the template breaks.** The image's entrypoint can't `chmod` its data directory (`Operation not permitted`) and exits during the golden boot. The golden snapshot is still taken, without that container's root filesystem, so every sandbox from the template then fails to restore: `private memory file "postgres:/" was neither in FS checkpoint nor in Sentry checkpoint`. The error doesn't say a container had exited.

**With the five capabilities, everything works:**

| Step | Result |
|---|---|
| Golden boot of the two-container template | 30 s |
| New sandbox from the template, first query (ready wait included) | 471 ms; `select version()` returns PostgreSQL 16.16 from the official image |
| Write 50,000 rows from the workspace container | 169 ms |
| Suspend (synchronous) | 516 ms |
| Resume and query | 277 ms; 50,000 rows, and the same postmaster start time: the server process was restored, not restarted |
| Tag the suspended sandbox | ready in 4 ms |
| Fork from the tag, first query | 451 ms and 272 ms (two forks); each has the 50,000 rows and the same running server |

- **The containers share localhost.** The workspace reaches Postgres at `127.0.0.1:5432`. They don't share a PID namespace or files: the workspace's `/proc/1` is the runner, and Postgres's Unix socket directory isn't visible, so clients use TCP.
- **Postgres's data lives in its container's root filesystem.** The memory and root-filesystem snapshot carries it; no volume was needed.
- **Per-container resource limits are ignored on gVisor** (one Sentry runs every container, per Substrate's docs). The sandbox's limits cover all of its containers.

## Conclusions

Adopted in [ADR 0021](../decisions/0021-image-services.md).

1. **A service can be a container from its own unmodified image.** This is the supported, non-Docker way to run image-defined services on Substrate. It needs no daemon, no privileges beyond the allowed list, and it keeps warm snapshots: forks start in under half a second with the service running and seeded.
2. **Capabilities are part of a service's definition.** Official images commonly drop privileges in their entrypoints and need `CHOWN`, `FOWNER`, `SETUID` and `SETGID`, sometimes `DAC_OVERRIDE`. Images that need anything outside Substrate's allowed list (`SYS_ADMIN`, `NET_RAW`, `MKNOD`, …) can't run.
3. **Every service must be ready before the golden snapshot.** A container that exits during the golden boot leaves a template no sandbox can restore from, with a misleading error. The core has to check each service's readiness before it accepts a template, and fail the build saying which service exited. Worth reporting upstream.
4. **Images must be in a registry the workers pull from, by digest.** In dev that's the kind registry. For teams' images (Docker Hub, GHCR, private registries) the builder would resolve each tag to a digest and copy the image into the organization's registry namespace, as it does for built images.

## Not tested
- The microVM class, where per-container limits are enforced and the snapshot format differs.
- Images that write to declared volumes (`VOLUME` in the image), multiple services, start order, and Redis or other images.
- Pulling from registries outside the cluster, and private registries.
- A service that takes long to become ready during the golden boot.
