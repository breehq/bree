# Harnesses: Claude Code and Codex in a Bree sandbox

Researched 2026-11-15. Probed locally with Claude Code 2.1.325 and codex-cli 0.146.0, behind an HTTP proxy and a fake API server. **Recheck when versions change.**

## ACP adapters

| | Claude Code | Codex |
|---|---|---|
| Package | `@agentclientprotocol/claude-agent-acp` (0.113.0) | `@agentclientprotocol/codex-acp` (2.12.1) |
| Runtime | TypeScript, Node 22+. Built on `@anthropic-ai/claude-agent-sdk`, which runs the `claude` CLI | TypeScript. Runs `codex app-server` and translates to ACP. Bundles `@openai/codex ^0.172` |
| Binary | `claude-agent-acp` (stdio) | `codex-acp` (stdio) |
| Resume | ACP v2 `session/resume` | ACP v2 `session/resume` (maps to `thread/resume`) |
| State on disk | `$CLAUDE_CONFIG_DIR/projects/<encoded cwd>/`. The cwd must match on load | `$CODEX_HOME/sessions/…/rollout-*.jsonl` plus SQLite state |
| Replaces | `@zed-industries/claude-code-acp` (deprecated) | `zed-industries/codex-acp`, the archived Rust version |

Both adapters run on Node, so Node is in every sandbox image.

**ACP v2 (Preview), checked 2026-11-27.** Both adapters serve v2 next to v1, chosen by `initialize`'s `protocolVersion`. A `session/prompt` sent while work runs steers it in both: claude-agent-acp hands it to Claude Code at once (priority "now"), and codex-acp injects it into the running turn with `turn/steer`; Codex holds commands and prompts during a review or compaction for the next turn. Both answer the prompt with its `messageId` when the agent takes it in, before the work it starts.

## Credentials: placeholders and injection

- **Claude Code, API key:** `ANTHROPIC_API_KEY` is sent as `x-api-key` and isn't validated locally. A placeholder works, and the egress gateway replaces `x-api-key` for `api.anthropic.com`.
- **Codex, API key:** `OPENAI_API_KEY` / `CODEX_API_KEY` is sent as `authorization: Bearer` and isn't validated. A placeholder works.
- **Codex, ChatGPT login:** refreshing the token POSTs the refresh token *in the body* and receives new tokens back, so header injection can't support it. It's also ruled out by the terms below.

## Terms: bringing your own subscription

- **Anthropic** ([legal and compliance](https://code.claude.com/docs/en/legal-and-compliance)): third parties may not "route requests through Free, Pro, Max, or Ultra plan credentials on behalf of their users", and "may not collect, store, or intermediate Claude.ai credentials or session tokens". For hosted sandboxes: "Customers may not pay for, resell, or intermediate Claude usage on their end users' behalf". A customer may provision its own API key for its own authorized users.
- **OpenAI:** using ChatGPT plans in third-party apps ("Sign in with ChatGPT") is in preview and limited to open-source and locally hosted apps. Paid or remotely hosted apps must apply. The Terms of Use forbid sharing account credentials.
- **Consequence:** injecting members' subscription tokens at the egress gateway is not allowed. **API keys owned by the customer are fine.** Reselling model usage needs a separate agreement. This is an open product decision; see the architecture doc.

## Transport

- **Codex's built-in `openai` provider always tries WebSocket first.** It falls back to HTTPS server-sent events immediately on HTTP 426, or after 7 failed attempts. Substrate's gateway answers upgrades with 403, so use a **custom provider** instead, which has WebSocket off by default:
  ```toml
  model_provider = "bree"
  [model_providers.bree]
  name = "OpenAI via Bree egress"
  base_url = "https://api.openai.com/v1"
  env_key = "OPENAI_API_KEY"
  wire_api = "responses"
  ```
  codex-acp also offers a "custom model gateway" auth method that does the same thing.
- **Claude Code** uses only HTTPS for normal work. Its WebSocket uses are the Chrome bridge, Remote Control and WebSocket MCP servers, and we use none of them.

## Hosts and locking down traffic

**Claude Code:** the model needs only `api.anthropic.com`. Set:
- `CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1` (no telemetry, error reporting, auto-update or feedback)
- `CLAUDE_CODE_DISABLE_OFFICIAL_MARKETPLACE_AUTOINSTALL=1`
- `ENABLE_CLAUDEAI_MCP_SERVERS=false`
- `skipWebFetchPreflight: true` in settings
- `cleanupPeriodDays` raised, because transcripts are deleted after 30 days by default

The probe saw no traffic beyond the model endpoint with these settings.

**Codex:** the model needs only `api.openai.com`. In `config.toml`:
```toml
check_for_update_on_startup = false
[analytics]
enabled = false
[feedback]
enabled = false
[otel]
metrics_exporter = "none"
[features]
plugins = false
apps = false
remote_models = false
```
The probe saw only the model endpoint with these settings.

## Custom CA (the egress gateway's)

- **Node** (Claude Code and both adapters): `NODE_EXTRA_CA_CERTS=<bundle>`.
- **Codex** (Rust, rustls with native roots): `CODEX_CA_CERTIFICATE=<bundle>`, or `SSL_CERT_FILE`. Setting `SSL_CERT_FILE` *replaces* the native root store, so point it at a bundle that also contains the system roots. Substrate's trust bundle includes `system-roots.ate.dev`.
- **git and curl:** `GIT_SSL_CAINFO` and `SSL_CERT_FILE`.
