# 0001: No agent in the core

**Status:** Accepted, 2026-11-15

## Context
A fast "interaction" agent in the core responds quickly but lacks a shell, and it forces every tool and capability to be built for two agents. Agent Substrate resumes sessions in well under a second, which removes most of the latency reason for having one.

## Decision
The core contains no LLM loop and makes no model calls. All agent work runs on the substrate, behind ACP. The quick-response duties go to deterministic code: acknowledging, resolving identity, routing and approvals.

## Consequences
- Tools are defined once, as MCP servers behind the tool gateway.
- Simple chat turns pay the harness's overhead. We measure it, and we mitigate it with warm sessions, instant acknowledgements, streaming and model choice.
- If we need a faster or cheaper agent later, it is a custom ACP agent on the substrate, not code in the core.
