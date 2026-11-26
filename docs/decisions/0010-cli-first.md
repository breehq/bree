# 0010: CLI first

**Status:** Accepted, 2026-11-26. Extends the agent-first rule (architecture rule 6).

## Context
- Bree is agent-first: every operation is a domain function exposed through the HTTP API and MCP. That makes the platform complete, but it doesn't give a person a way to use it. Without a decision, the first human interface would be a web UI, and the web UI would quietly become where features land first.
- Bree will be self-hosted. Whoever installs Bree, and later the team using it, needs to set it up and run it without a web UI: create the organization, connect Slack, GitHub and Linear, add model keys, and configure skills and policy.
- Engineers and their coding agents already live in terminals. A CLI that a person can use and an agent can script serves both with one tool.
- The page at `/poc` in the core and `mix bree` are throwaway debugging tools, not product.

## Decision
**The CLI is Bree's first human interface.** Anything a future web UI could do, the CLI does first. A capability is done when it is a domain function, exposed through the API and MCP, and usable from the CLI. A web UI may come later. It only ever catches up and never leads.

The CLI covers the whole lifecycle:
- **Setup and onboarding:** first run against a fresh install, creating the organization, claiming ownership, and connecting Slack, GitHub and Linear. Those connections are OAuth installs that need a human's consent, so the CLI opens the URL and waits for the result. Model keys, members and their external identities.
- **Configuration:** skills, instructions, tool connections, policy and standing intents, all versioned and audited (architecture, Configuration).
- **Day to day:** conversations, tasks (open, watch live, steer, cancel), approvals, and the audit trail.

How it is built:
- **Go, in `bree-cli`.** It ships as a single static binary for macOS, Linux and Windows, with nothing to install alongside it.
- **It uses only the public API**, authenticated as a principal like any other client. It gets no database access, no admin backdoor and no endpoints of its own. If the CLI needs something, the API gets it.
- **It works for people and for agents.** Every command has `--json` output. Every prompt can also be answered with a flag, so nothing requires a TTY. Exit codes are stable. An agent can drive Bree from a terminal as well as through MCP.
- **The API carries a version.** The CLI states the versions it supports and refuses to run against a server outside that range, as the core does with the runner.

## Consequences
- The API must cover everything, setup included, before anything is built on top of it. Gaps show up as missing CLI commands, which is the point.
- The OpenAPI spec becomes a real contract. The CLI's client and the SDKs are built from it.
- `mix bree` is retired once the CLI covers what it does. The `/poc` page stays a dev-only debugging aid until a real UI exists, if one ever does.
- A web UI, if we build one, calls the same domain functions and API (rule 6). It adds no capability of its own.
- The CLI's target design is in bree-cli's [`docs/design.md`](https://github.com/benjaminwood/bree-cli/blob/main/docs/design.md), covering sign-in, credentials, onboarding, output, the API client and distribution. It also lists what each part needs from the core. Pieces are built when the work in hand needs them.
