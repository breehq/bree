# 0017: GitHub: identity, credentials and sources

**Status:** Proposed, 2026-11-27. Builds on 0011 (people and sign-in), 0012 (secrets), 0014 (environments) and 0016 (environment builds).

## Context
- Real development work means repositories: building an environment from a branch, a workspace that holds the code, and pushes and pull requests that people can review.
- Rule 2: nothing in a sandbox holds a credential. Effects go through Bree's gateways, which inject credentials themselves.
- **Substrate's egress gateway can't scope GitHub access.** Its rules match a hostname and port only, not a path or a body, and its credential lookup sees only the actor (checked against v1.0.0). A token injected for `github.com` would reach every repository the token can, and every branch.
- **GitHub tokens are broad.** A person's user token reaches every repository both they and the app can reach. An installation token can be narrowed to one repository and a few permissions.
- When Bree acts for a person, the work must be theirs: their name on commits, their permissions, their pull request. When Bree acts on her own, the work must say so.

## Decision

### A GitHub App per install
- Each install creates its own GitHub App through GitHub's manifest flow, started from the CLI (`bree github connect`) and finished in the browser. The core keeps the app's private key and webhook secret in instance-level secret storage, encrypted with the install key (0012).
- A GitHub organization or account installs the app. The installation is linked to one Bree organization.
- **Repositories** are the installation's repositories that the organization uses: provider, GitHub's repository id, `owner/name` and default branch. An environment may name a repository and the path of its definition.

### Who acts: the turn's principal, with no fallback
- **A person's turn acts as that person,** with their GitHub user token (a GitHub App user token, linked with `bree auth link github`). Without a usable link, the action fails and says how to fix it. **It never falls back to the app.**
- **Bree's own turns act as the app**: scheduled work, upkeep she starts, events no person asked for. They run as Bree's agent principal, and the app is that principal's identity.
- **Work a person triggers through GitHub is theirs.** A comment that mentions Bree, a label, a review request: the turn runs as that person.
- **Commits** carry the acting principal as author and committer: a person's GitHub name and noreply email, or the app's bot identity. The core sends it with each turn, and git in the workspace refuses to commit without one rather than guess. This is attribution, not authority: the agent could rewrite it, so the boundary is the push, which the git gateway authenticates as the turn's principal.
- Commit signing comes later. A signing key can't live in the sandbox.

### Sources: fetched by the control plane
- bree-builder fetches a git ref itself, outside any build step, with a read-only installation token the core mints for that one fetch (no token for public repositories). The tree goes into the organization's source store, so a git build is a local build from there on (0016).
- A build records its source: an upload, or a repository, ref and commit.

### Workspaces and pushes: through a git gateway
- A workspace's `origin` is Bree's **git gateway**, not GitHub. The gateway serves git's smart HTTP protocol, and nothing else, for the task's repository:
  - It authenticates the actor with the actor JWT Substrate injects, as the tool gateway does.
  - It asks the core, per request, for the task's repository, the acting principal and a token narrowed to that repository.
  - On a push, it reads the ref updates and allows only branches under `bree/`. It refuses deletes and force-pushes to branches Bree didn't create.
  - It injects the token, forwards to GitHub, and audits every push with its principal.
- At task start the workspace checks out the task's ref through the gateway. The image already holds the commit it was built from, so this is a small fetch.
- **API actions go through MCP tools only**: opening a pull request, commenting, reading checks. `api.github.com` stays closed to sandboxes.
- The gateway is Go, beside bree-egress: in the data path, streaming, and with no state of its own.

### Later
- **The GitHub surface:** webhooks, Bree mentioned in issues and pull requests, builds on push so a branch's environment is warm before anyone asks, and build results as check runs.

## Consequences
- **New pieces:** the app's manifest flow and installation links; repositories; user links to GitHub; the git gateway; the core's token minting and caching; git sources in bree-builder; MCP tools for pull requests.
- People who signed up without GitHub link it before Bree can push for them, which a CLI command does.
- Every push is attributable and auditable, and scoped to one repository and Bree's branches, whatever the token could reach.
- **Open:**
  - Whether organizations can change the branch rule (a prefix, or protected branches only).
  - Commit signing.
  - Repositories on other forges.
