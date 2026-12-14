# 0006: The runner is reached through Substrate's router; Substrate's gateway enforces egress

**Status:** Accepted, 2026-11-15. Amends the mechanism in 0003 and the role of `bree-egress` in 0005.

## Context
Agent Substrate's documentation settles three things we had designed differently:
- Traffic reaches a sandbox (Substrate calls it an actor) through Substrate's router, and that traffic is what wakes a suspended sandbox.
- The sandbox's egress gateway blocks outbound WebSocket and raw TCP.
- The gateway already denies by default, intercepts TLS and injects credentials. It does this through a pluggable credential provider that receives the identity of the sandbox it has verified.

## Decision
- The runner is a server. The core reaches it through Substrate's router. The runner never dials the core.
- Substrate's egress gateway is the egress enforcement point. We don't run a second proxy in front of it or behind it.
- `bree-egress` is a Substrate credential provider for `ate-secret://bree.bot/...` URIs. It resolves sandbox → session → current turn principal → credential, asking the core, and fails closed.
- The core generates each sandbox's `EgressPolicy` from the organization's policy and the session's intent.
- Calls from a session to the core's MCP tool gateway carry an actor JWT, which the egress gateway injects.

## Consequences
- 0003's rule holds unchanged: no credential enters the sandbox. The mechanism is now Substrate's, and it is pluggable.
- The availability of `bree-egress` sits on the path of every credentialed request. If it is down, requests fail closed with 503, which can be retried.
- We depend on Substrate's gateway for enforcement, so we track its releases and security fixes closely.
