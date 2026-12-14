# 0002: Runner and harnesses on Substrate, end to end

**Date:** 2026-11-15 · **Substrate:** v1.0.0, microVM class (Kata on Cloud Hypervisor), 2 vCPU / 2 GiB per sandbox · **Image:** `bree-substrate` sandbox (Node 22, Claude Code 2.1.325, codex-cli 0.166.0, claude-agent-acp 0.107.0, codex-acp 2.6.0, bree-runner 0.1.0) · **Cluster:** as in [0001](0001-substrate-smoke.md)

A driver (`bree-runner/scripts/drive.ts`) stood in for the core. It minted EdDSA JWTs and reached each sandbox through Substrate's router (`kubectl ate proxy`), opened a session, sent a turn and read the event log.

## What works

- **The whole path:** driver → router → runner → ACP → harness → egress gateway (TLS interception, credential injected) → model API → back through the event log. This holds for both Claude Code and Codex.
- **No credential in the sandbox.** The harnesses hold placeholders. httpbin echoed `Authorization: Bearer injected-by-egress` for a request the sandbox sent with `Authorization: placeholder`.
- **Codex uses no WebSocket** with the custom `model_provider`: only plain HTTPS `POST /v1/responses`.
- **The golden snapshot carries the runner,** and each sandbox reads its own identity from the `actorMetadata` volume on every request. The identity can't be read once at startup, because every sandbox restores from the golden sandbox's memory.
- **Failures surface.** Claude Code with an invalid key ends the turn with `turn_failed: Authentication required`.

## Measurements (live harness in memory)

| What | Claude Code | Codex |
|---|---|---|
| Resume through the router (`/healthz` on a suspended sandbox) | 0.60–0.92 s | — |
| Suspended → session ready → turn accepted | 0.73–0.88 s | 0.69 s |
| Suspended → first harness event | 2.0–2.6 s ¹ | 1.0 s |
| `SuspendActor`, async / sync | 0.7–1.1 s / 2.0–2.4 s | — |
| First turn on a fresh sandbox (cold harness start) | — | 4.5 s to session ready |

¹ The first event was Anthropic's 401 reply to the invalid dev key, so this covers resume, the harness preparing its request, and one round trip to the API. With a valid key, the model's own time to first token comes on top.

Timings with a valid model key are still to come.

## Problems found

1. **The egress gateway dials IPv6 on an IPv4-only cluster.** `immediate_connect_error: Network is unreachable` to `[2607:6bc0::10]:443`, which the client sees as a 503. Claude Code retries 503s, so the turn appeared to hang. Workaround: cluster DNS returns no AAAA records (`bin/dev`). The sandbox also prefers IPv4 through `gai.conf` and Node's `ipv4first`, but that wasn't enough on its own, because the gateway resolves the name itself.
2. **The egress gateway resumed TLS sessions across hostnames.** Requests for `api.openai.com` failed SAN verification against `api.anthropic.com`'s certificate, and the reverse, even from a sandbox that had never contacted Anthropic. The cause: Envoy 1.39.5 (Substrate v1.0.0) keeps one upstream TLS session cache per cluster, not per SNI. Cloudflare-fronted origins accept another host's session, and Envoy then re-verifies the cached certificate against the new name. Stats: 10 handshakes, 9 session reuses, 176 SAN failures. It's fixed in Envoy 1.40 (envoy#45982) and proposed for Substrate in the open PR substrate#1764. Workaround: `max_session_keys: 0` on the gateway's upstream TLS contexts (`bin/dev`). After the fix, alternating Claude and Codex turns gave 23 out of 23 clean responses. Before it, the failure stayed safe: TLS verification blocked every bad connection. It also shows the gateway shares state between tenants, which is worth watching.
3. **Codex reports upstream errors as agent text.** A 503 from the model API came back as an `agent_message_chunk` ("unexpected status 503…") and a turn that ended `end_turn`. That failure doesn't fail loudly. The runner or core needs to detect it, because the harness won't.
4. **The dev script picked up an ambient credential.** `bin/dev-deploy` read `OPENAI_API_KEY` from the environment and stored it as the cluster's dev secret. Fixed: it now only takes `BREE_DEV_*_API_KEY`.
5. Rootless Docker on NixOS needed adapting: a `docker` shim for kind's `/lib/modules` mount and for a `chmod` on `/dev/kvm`. gVisor still needs the `cpuset` controller delegated to user managers. Everything here ran on microVM.
