# 0005: Repository boundaries

**Status:** Accepted, 2026-11-15

## Decision
- **`bree-core`** holds the control plane. The MCP tool gateway and the platform API, MCP and web UI stay in it: they are domain code that holds credentials, and splitting them out would move secrets across another boundary.
- **`bree-runner`** is its own repo even though it's small. It owns the core–runner protocol, and the core declares which versions it accepts.
- **`bree-substrate`** holds the platform the runner runs on, and the **sandbox images**. The images belong with the platform that runs them, and they take in runner releases as an input.
- **`bree-egress`** exists from the start. It is security-critical, sits on the path of every outbound request and scales independently of the core.
- `bree-infra`, `bree-evals`, `bree-cli`, `bree-skills` and `bree-site` are planned. Each is created when its first code lands.

## Consequences
- The cloud foundations in `bree-infra` and the workload platform in `bree-substrate` are separate so that they can have different access controls and blast radius.
- Adding a repo means updating the manifest, `.gitignore` and the table in the architecture doc together.
