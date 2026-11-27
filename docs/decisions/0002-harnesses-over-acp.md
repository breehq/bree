# 0002: Claude Code and Codex over ACP, at parity

**Status:** Accepted, 2026-11-15. Amended by 0020: the runner speaks ACP v2 and bridges it to the core.

## Context
Teams already use Claude Code and Codex, and members want their own subscriptions to work. We aren't sure whether we'll eventually want a harness of our own.

## Decision
The runner drives harnesses through ACP. Claude Code and Codex are supported equally from day one. Harness-specific behavior lives in the runner. A conformance suite runs the same scenarios against every harness.

## Consequences
- Adding a harness means adding an ACP adapter and passing the conformance suite.
- Enforcement can't depend on a harness's hooks or permission modes. It lives in the gateways (see 0003).
