# Agent Substrate: integration notes

How Bree uses Agent Substrate, checked against the source of v1.0.0 (`.dev/substrate-v1.0.0/` after `bin/dev up`). Paths are relative to that checkout. Re-check these notes when the pinned version changes.

## Object model

- **Atespace**: the naming and authorization boundary. Sandboxes, templates and tags live in one, and it is the *only* authorization scope. An editor of an atespace can create, resume, suspend, tag and clone any sandbox in it. There are no quotas (threat T-33). Never reuse the name of a deleted atespace.
- **ActorTemplate** (`api/ateapi/v1/ateapi.proto` ~1153–1680): `containers[]` (the image must be pinned by `@sha256`; literal `env` only; `command`/`args` without `$(VAR)` expansion; `wakeupProbe`; `volumeMounts`), `volumes[]` (`durableDir`, read-only `image`, `systemInfo`), `resources.limits` (required, immutable), `snapshotConfig.preferredFidelity`. There is no `ports`, `workingDir` or `runAsUser`: the image's `USER` and `WORKDIR` apply. Templates are immutable: to change one, create a new version and `UpdateActor` suspended sandboxes onto it.
- **Golden snapshot**: per template, the controller boots a temporary sandbox, waits for its wakeup probe, snapshots it and publishes a tag. New sandboxes start SUSPENDED from that tag. A sandbox created before the tag exists cold-boots.
- **Actor**: what Substrate calls a sandbox, one per Bree session. States: RESUMING, RUNNING, SUSPENDING, SUSPENDED, CRASHED, DELETING, REVERTING.

## Control API (`ateapi`, gRPC)

- `substrate.ateapi.v1.Control` on `api.ate-system.svc:443`, reachable only from inside the cluster. The client's namespace must be labeled `ate.dev/api-access=true`, and the client authenticates with a pod certificate or a projected service-account token (audience `api.ate-system.svc`). Its principal then needs `editor` in the atespace's access policy.
- RPCs used: `Create/Get/List/Update/Suspend/Resume/Revert/DeleteActor`, `Create/Get/Update/DeleteActorEgressPolicy`, `CreateActorTemplate`, `CreateAtespace`.
- **No watch or stream.** Poll `GetActor`.
- Go stubs: `go.ate.dev/substrate/api/ateapi/v1`. For Elixir, generate them from the proto.

## Ingress: the core → runner path

- The router at `atenet-router.ate-system.svc:443` requires mTLS. The client's SPIFFE ID must be in `--ingress-allowed-spiffe-ids`, and an allowed ID can reach **every** sandbox. Per-session authorization is ours: the runner checks a session token.
- Address a sandbox with the header `ate-target-actor: <atespace>/<actor>`. Traffic goes to **port 80** in the sandbox.
- **A request to a suspended sandbox resumes it.** The router parks the request (5 s budget per sandbox by default) while the sandbox resumes.
- WebSocket upgrades are supported inbound, but the route timeout (`--route-timeout`, default **5 min**) likely caps a stream's lifetime. The runner protocol therefore must not depend on long-lived connections (see the architecture doc).
- `kubectl ate proxy actor` is for development only. It uses the `atenet-client` identity.

- **Erlang/OTP clients can't authenticate to the router.** The router's TLS CertificateRequest lists ECDSA and RSA signature algorithms but not Ed25519, while Substrate's pod-identity CA signs client certificates with Ed25519. Go's TLS client sends the certificate anyway. OTP checks the issuer's signature algorithm against the server's list and sends no certificate, so the router answers `certificate_required`. No OTP option changes this. The upstream fix: the router advertises Ed25519, or the pod-identity CA uses ECDSA P-256 (as the actor-ID CA already does). Until then, the core needs a sidecar that holds the client certificate. In dev, `dev/router-bridge` does this, listening on loopback only.

## Wake and lifecycle

- `wakeupProbe.httpGet{path, port}` is polled until it returns HTTP 200 on every wake, whether cold boot or restore, and never while the sandbox is running. If the probe times out, the sandbox goes CRASHED and needs `RevertActor`. This probe is the runner's only per-wake signal.
- Egress works before the probe passes. Ingress waits for it.
- Nothing suspends automatically. The core suspends. On worker eviction the sandbox gets SIGTERM: the runner must **not** exit, and the core must call `SuspendActor` in synchronous mode within 30 minutes.
- Expect inbound streams to break at suspend. Only suspend idle sandboxes.

## Snapshots

- Fidelity is a ceiling set per template: `VOLUMES` or `ROOTFS` (cold boot), or `MEMORY` (processes resume where they stopped; `/tmp` survives). A memory restore without a compatible worker falls back to a ROOTFS cold boot.
- Suspend is **asynchronous** by default: the snapshot stays on the node and uploads after 5 minutes, so it is lost if the node dies first. **Synchronous** returns only once the snapshot is in object storage.
- Snapshots contain everything in memory, including the conversation, and are **not encrypted per sandbox**. Anyone with editor rights on the atespace can clone them.
- Google's published figures are "resume <500 ms, >500 activations/s". There are no published measurements.

## Egress

- Each sandbox has one `EgressPolicy` (`default`), up to 256 rules, each one of `http`, `https` (TLS interception, which allows `effects`) or `tlsPassthrough` (no effects). A sandbox **without a policy has no egress at all**. Create the policy before the first resume.
- `effects.replaceHeaders[]`: the named header must already be present, with any placeholder value. Its value comes from `credentialUri` (`ate-secret://<class>/...`) or `actorJwt{audiences, expirationSeconds}`. Every failure denies the request.
- **Outbound WebSocket and other HTTP upgrades under `http`/`https` rules get a 403.** `tlsPassthrough` would let them through, but injection is impossible there.
- Policy changes are full replacements, and the gateway picks them up within about 10 s (it caches them).
- CA trust: a `systemInfo` volume with `trustBundle{names: [egress-mitm.ate.dev, system-roots.ate.dev]}`, mounted at, for example, `/run/ate/egress-trust-bundle`. No env var is set for you: set `NODE_EXTRA_CA_CERTS`, `SSL_CERT_FILE` and `GIT_SSL_CAINFO` yourself. The file is refreshed in place on restore.
- Credential provider plugin: `api/credprovider/v1/credprovider.proto`, `FetchSecret`. The gateway dials it with mTLS as `spiffe://cluster.local/ns/ate-system/sa/atenet-egress` and passes the SPIFFE ID of the sandbox it verified.

## Security gaps to track

- Workers run as root with `SYS_ADMIN` and `NET_ADMIN`, so the sandbox (gVisor or a microVM) is the boundary that matters.
- Snapshot scrubbing on delete is in progress (T-27). There are no quotas or rate limits (T-33). Snapshots aren't encrypted per sandbox. Any atelet can read any sandbox's egress policy (#1564).
- See `docs/security/threat-model.md` and `docs/threats.json` in the checkout.
