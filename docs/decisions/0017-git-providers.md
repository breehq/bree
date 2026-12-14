# 0017: Git providers: identity, credentials and sources

**Status:** Accepted, 2026-11-27. Builds on 0011 (people and sign-in), 0012 (secrets), 0014 (environments) and 0016 (environment builds).

## Context
- Real development work means repositories: building an environment from a branch, a workspace that holds the code, and pushes and pull requests that people can review.
- GitHub comes first. GitLab and other providers must be able to follow without reworking the design, so nothing outside a provider's own module may assume GitHub.
- Rule 2: nothing in a sandbox holds a credential. Effects go through Bree's gateways, which inject credentials themselves.
- **Substrate's egress gateway can't scope access to a repository.** Its rules match a hostname and port only, not a path or a body, and its credential lookup sees only the sandbox (checked against v1.0.0). A token injected for a provider's host would reach every repository the token can, and every branch.
- **Providers' tokens are broad.** A GitHub user token reaches every repository both the person and the app can reach; a GitLab personal or OAuth token reaches whatever the person can. Some token kinds can be narrowed to one repository; a person's usually can't.
- When Bree acts for a person, the work must be theirs: their name on commits, their permissions, their pull request. When Bree acts on its own, the work must say so.

## Decision

### Providers
- **A git provider is a module behind one behaviour** (`Bree.GitProvider` in the core). It owns everything that differs between providers:
  - connecting an organization (on GitHub, an app installation);
  - linking a person's account;
  - minting and refreshing tokens, and how a token is presented over HTTP;
  - commit identities;
  - verifying and normalizing webhooks;
  - API actions such as opening a pull request.
- Everything else is provider-neutral: the data model, the builder, the git gateway, MCP tools and the CLI. They speak plain git over smart HTTP, or call the behaviour.
- **Terms:** a **connection** links a provider account or group to a Bree organization (a GitHub App installation, later a GitLab group). A **pull request** is the domain term for a proposed change; on GitLab it's a merge request.

### The data model
- **Connections:** organization, provider, the provider's id for the account or group, and its name.
- **Repositories:** organization, connection, provider, host, the provider's repository id, path (`owner/name`, or a GitLab group path), and default branch. The provider's id is the key, so renames don't break links.
- **People's provider accounts** are linked identities (`user_identities`, keyed by provider, as 0011 has them).
- An environment may name a repository and the path of its definition. A build records its source: an upload, or a repository, ref and commit.

### GitHub, the first provider
- Each install creates its own GitHub App through GitHub's manifest flow, started from the CLI (`bree git connect github`), or from the sign-in page of a fresh install (ADR 0011), and finished in the browser. The same app signs people in. The core keeps the app's private key and webhook secret in instance-level secret storage, encrypted with the install key (0012).
- A GitHub organization or account installs the app: that installation is a connection. An owner connects one with `bree git connect github`, and can connect only an installation GitHub says their linked account can reach. An installation belongs to one organization.
- A person links their account by authorizing the app (`bree auth link github`), which gives Bree a user token that acts as them. The core keeps it sealed by the install keyring and refreshes it; when it can't, the person links again.
- Repositories are added through the connection for their owner (`bree git repos add owner/name`).
- Installation tokens are narrowed to one repository and the permissions an action needs.

### Who acts: the turn's principal, with no fallback
- **A person's turn acts as that person,** with their token at the repository's provider. Without a usable link, the action fails and says how to fix it. **It never falls back to Bree's identity.**
- **Bree's own turns act as Bree**: scheduled work, upkeep it starts, events no person asked for. They run as Bree's agent principal, whose identity at a provider comes from the connection (on GitHub, the app's bot).
- **Work a person triggers through a provider is theirs.** A comment that mentions Bree, a label, a review request: the turn runs as that person.
- **Commits** carry the acting principal as author and committer: their name and their identity at the repository's provider (on GitHub, the noreply address), or Bree's identity there. The provider comes from the repository, never from a default. The core sends the identity with each turn, and git in the workspace refuses to commit without one rather than guess. This is attribution, not authority: the agent could rewrite it, so the boundary is the push, which the git gateway authenticates as the turn's principal.
- Commit signing comes later. A signing key can't live in the sandbox.

### Sources: fetched by the control plane
- bree-builder fetches a git ref itself, outside any build step, with a read-only credential the core mints for that one fetch (none for public repositories). It fetches only from hosts it's configured to allow. The tree goes into the organization's source store, so a git build is a local build from there on (0016).

### Workspaces and pushes: through a git gateway
- A workspace's `origin` is Bree's **git gateway**, not the provider. The gateway serves git's smart HTTP protocol, and nothing else, for the task's repository:
  - It authenticates the sandbox with the actor JWT Substrate injects, as the tool gateway does.
  - It asks the core, per request (`/internal/v0/git/authorize`), proving itself with its service-account token. The core decides everything: the sandbox must belong to a task agent whose task works in that repository. A fetch gets a read-only token for that repository alone. A push gets the running turn's principal's credential: their linked token, or Bree's app token narrowed to the repository for its own turns. The gateway holds no credential beyond the request, and reports each push's result to the audit log.
  - On a push, it reads the ref updates and the core checks them against the repository's push rule: branch patterns an owner sets (`bree git repos set --push-branches`), `bree/*` by default and `*` for any branch. Tags and deletes are refused.
  - It forwards to the provider with the credential, and audits every push with its principal.
- At task start the workspace checks out the task's ref through the gateway, at the commit its environment was built from. The egress gateway injects the sandbox's actor JWT on requests to the git gateway, so git in the sandbox holds only a placeholder header.
- **API actions go through MCP tools only**: opening a pull request (`open_pull_request`, built), commenting, reading checks. Providers' API hosts stay closed to sandboxes.
- The gateway is Go, `bree-gitgw`, a second binary in the egress repo: in the data path, streaming, and with no state of its own.

### Webhooks: a listener of their own
- Webhooks arrive on their own server and port, which serves only `POST /webhooks/<provider>`. It's the only part of the core meant to face the internet, so exposing it exposes nothing else.
- Every delivery's signature is checked over the raw body before the body is read as data. Without a configured secret every delivery is refused. A delivery is taken once by its id: providers sign the body but not a time.
- A valid signature proves only that the provider sent a delivery, and anyone can install a public app. A delivery through an installation no organization connected is ignored before anything is written, and a push is owed to a repository only through the connection it was added under.

### Later
- **Each provider's surface:** webhooks, Bree mentioned in issues and pull requests, builds on push so a branch's environment is warm before anyone asks, and build results as checks.

## Consequences
- **New pieces:** the provider behaviour and its GitHub module; connections and repositories; linking people's accounts; the git gateway; the core's token minting and caching; git sources in bree-builder (built); MCP tools for pull requests.
- People who signed up another way link their provider account before Bree can push for them, which a CLI command does.
- Every push is attributable and auditable, and scoped to one repository and Bree's branches, whatever the credential could reach.
- Adding a provider means a module, its connect and link flows, and its webhook adapter. Nothing else changes.
- **Open:**
  - Commit signing.
  - Self-hosted providers (GitHub Enterprise Server, self-managed GitLab): the host is already part of a repository, but connecting to one isn't designed yet.
