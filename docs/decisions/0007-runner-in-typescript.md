# 0007: The runner is TypeScript for now

**Status:** Accepted, 2026-11-15

## Context
Both ACP adapters (`claude-agent-acp` and `codex-acp`) are TypeScript programs on Node 22, and Claude Code ships through npm. So every sandbox image already contains Node. The ACP TypeScript SDK is the reference implementation.

## Decision
`bree-runner` is TypeScript on Node 22, with minimal runtime dependencies (`@agentclientprotocol/sdk`, `jose`).

## Consequences
- The runner adds no new runtime to the image. It costs a Node process (tens of MB) in every snapshot.
- We may rewrite it in Go later, for example if snapshot size or memory dominates resume time, or once the protocol settles. The versioned core–runner protocol keeps that rewrite invisible to the core.
