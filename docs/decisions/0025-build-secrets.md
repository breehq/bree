# 0025: Secrets for builds and agents

**Status:** Accepted, 2026-11-29. Amends 0016's "no step receives a secret" and 0012's model credentials and credential checks. Settles 0023's open item on credentials for steps and 0021's on private images. Builds on 0012 (secrets in the core), 0022 (agents build environments) and 0023 (the executor).

## Context
- **Builds need credentials.** Private package registries, private git dependencies, private images, license files, keys to decrypt seed data.
- **The vault existed, but only model keys used it.** Secrets are envelope-encrypted per organization and write-only (0012). There was no general way to set one, and nothing let a build use one.
- **Most credentials are for HTTP.** A registry token can be added to a request at egress, so the step never holds it. That's how agents get theirs (0006).
- **Some can't be.** A tool that reads an SSH key, a license file or a decryption key from disk has to see the value.
- **Whoever writes the definition runs the step.** A step that holds a secret can print it, copy it into its output, or send it to any host the egress policy allows. Definitions change on branches and in pull requests, and agents change them and build them (0022). A secret given to every build is given to every agent, which rule 2 forbids.
- **The core already knows which builds are trusted:** a push to the repository's default branch that no task started. Only those write tool caches (0023).
- **Agents had one hardcoded use of secrets.** `bree-egress` resolved only the model credentials, from a list in the core, and `bree models` set them. A team couldn't give its agents a credential for anything else, such as an issue tracker's API.

## Decision

### Organization secrets
- **One vault, one API, one command.** `bree secrets set|grant|list|show|remove` and the HTTP API manage every secret of an organization. Values go in, on stdin or exactly from a file, and never come out. Only owners manage them, with the setup scope.
- **Model credentials are secrets named after their provider.** `bree secrets set anthropic` takes an API key or a Claude token, and `openai` an API key. The kind comes from the credential's shape, and the use is fixed: the agents of that provider's harness, at its API (0012). A model credential's grant can't change, and no other secret may name a provider's API host.
- **Every secret has a version,** counted each time its value is set.
- **Every secret has a grant** saying what may use it, and how. A secret with no grant is used by nothing. The grant belongs to the organization, never to a definition, so a definition can't send a secret to a host its grant doesn't name.

| Grant | Meaning |
|---|---|
| `egress` | Hosts (`*.example.com` allowed, a bare `*` not); `for` whom: `builds`, `agents`, or both; and how to present the secret: a `header` with an optional `prefix`, or, for builds only, basic auth with a `username`. |
| `mount` | Steps that list it receive it as a file. |
| `images` | `registries` the builder pulls base and service images from with it, as basic auth with a `username`. |
| `repositories` | Which repositories' builds and task agents may use it. Empty means all. A front agent works in no repository, so it gets only secrets without this limit. |
| `refs` | Which builds may use it: `trusted` (the default) or `any`. A mounted secret goes only to trusted builds, so `mount` with `any` is refused. |

### Egress credentials for agents
- **The core writes them into agents' egress policies.** An agent's policy gets a rule for each secret granted to agents where it works: the secret's hosts, and the header Substrate's egress gateway replaces with the credential URI. That's the same path the model credential takes (0006, 0012), and the agent never sees the value.
- **`bree-egress` checks the grant at each request.** The core resolves a credential for an agent only if it's its harness's model credential, or if the secret's grant gives it to agents and allows the agent's repository. A grant taken away stops at the next request.
- **Running agents follow the grant.** When a grant to agents changes, or such a secret is removed, the core writes every live agent's egress policy again.
- **Each host has one agents' credential.** Two secrets can't give agents a credential for the same host, so a policy never has two rules for one host.
- **Basic auth isn't offered to agents.** Substrate's gateway replaces a header with a credential and a prefix, and can't encode a username and password.

### What a build receives
- **The core sends the builder what a build may use, with the build's request:**
  - **versions:** every secret its steps may mount, with its version;
  - **mounts:** their values, when the build is trusted or approved;
  - **credentials:** the egress credentials its grants allow;
  - **registries:** the registry credentials its grants allow.
- **The builder holds them in memory for the build alone,** in a job that is never written to disk, and passes each step only what it uses over the executor's authenticated API. Nothing records a value: no event, log, explanation or result.
- **The core audits each release** (`build.secrets_released`, naming each secret and version), and the builder reports each mount (`build.secrets_mounted`) and each connection that carried a credential (`build.step_egress`). Each event is attributed to the build's principal.

### Egress credentials, first
- **The executor's egress proxy adds them.** A step whose build has credentials gets a CA of its own, made when the step starts. For a host a credential names, the proxy terminates the step's TLS with a certificate from that CA. It replaces the named header and forwards the request to the address it resolved, verifying the server against the executor's trusted roots. A request on that connection for another host gets no credential. Credentials go only over TLS. Other hosts pass through untouched.
- **The step's containers trust the CA through their environment:**
  - `SSL_CERT_FILE`, `CURL_CA_BUNDLE`, `REQUESTS_CA_BUNDLE`, `GIT_SSL_CAINFO` and `PIP_CERT` point at a bundle of the image's own roots plus the CA;
  - `NODE_EXTRA_CA_CERTS` points at the CA alone.

  Both are mounted read-only at `/run/bree-ca`. The image's files are left as they are, so a step can still install or update `ca-certificates`. Image services beside the step get neither.
- **No definition change is needed.** A step that fetches from a private registry works once the organization grants a token for that host.
- **Egress credentials aren't in a step's key.** Like any fetch, they make a step non-hermetic, so definitions pin what they fetch.

### Mounted secrets, when egress can't
- **A step declares them:**
  ```yaml
  steps:
    seed:
      run: bin/seed
      secrets: [seed-key]
  ```
  Each one is a read-only file, `/run/secrets/<name>`, on a tmpfs that only that step's container mounts, for that run. `/run` is never part of a layer (0023), and image services beside the step don't see it. Secrets aren't offered as environment variables, which leak to child processes and `/proc`.
- **A step's key covers each secret's name and version, never its value** or a hash of it. Setting a secret again reruns the steps that mount it, and the step's log says so.
- **Only trusted builds receive mounted values,** unless an owner approved the secret for the environment. Another build that reaches such a step, with no recorded result for it, fails there. The step's key needs only the version, so another build reuses a trusted build's result for an unchanged step.
- **An owner approves a secret once per environment.** `bree builds approve <build> --secret <name>` approves it for that build's environment in its repository, then builds it again with the same source and task. Every later build of that environment receives it, mounted or at egress, whoever starts the build and whatever branch it builds. An agent can't approve.
  - An approval ends when an owner revokes it (`bree builds approvals revoke <id>`) or the secret is deleted. A new value keeps it. A grant that no longer covers the repository releases nothing, approval or not.
  - Approvals are audited (`build.secrets_approved`, `build.secrets_revoked`), and so is each release.
  - A failed build that was refused secrets names every one of them, mounted or at egress, with the approve command, so one approval covers what the environment needs.
- **Output is checked.**
  - The executor masks every value a step received in its log, egress credentials included.
  - A step that printed a mounted value fails.
  - Each captured layer, service data included, is searched for each mounted value, raw and base64-encoded. A match fails the step, and its result isn't kept.
  - Values shorter than 4 bytes aren't masked, and those shorter than 8 aren't searched for: they'd match too much.

  This catches mistakes, not a determined step. The trust rule is the boundary.

### Private images
The builder pulls base and service images with a secret granted `images` for their registry (`docker.io` names Docker Hub). Only the builder uses it, never an executor or a step. Images are pinned by digest and copied into the organization's registry, as before (0021).

## Consequences
- **Rule 2 holds.** No session receives a secret. An agent can use a granted credential, through its gateway, and only at the hosts its grant names. A response that echoes the credential back would show it to the agent, as it would for a model credential. An agent can change and build an environment, but only a merge to the default branch or an owner's approval puts a mounted secret in a step it wrote.
- **An approval gives the secret to the agents that build the environment.** They can change its steps on a branch, and a step can send the secret to a host or write it into the snapshot their workspace starts from. No one reviews that change first. An owner approves what they'd hand anyone working in the repository, and keeps other secrets to trusted builds. Asking again per tree or per build would add friction without telling the owner anything new.
- **Teams can build against private registries, private dependencies and private images,** and give agents credentials for other APIs, without putting a credential in the repository. `bree models` is gone.
- **A tool that ignores those variables, or pins certificates,** can't use a credential for an intercepted host. Other hosts are unaffected.
- **A mounted secret can still leave** through a host the egress policy allows, or in a form the scan doesn't catch. The grant and the trust rule limit who can write a step that does it.
- **A task agent isn't told about the build an approval starts.** The person who approved it says so in the thread; later builds of the environment succeed on their own.
- **Open:**
  - Short-lived credentials by federation (OIDC tokens a step trades with a cloud or registry) instead of stored ones.
  - Git dependencies fetched through the git gateway as the build's principal, instead of a stored token.
  - MCP tools for an agent to list secrets and their grants, never their values.
  - Limiting an agents' grant to the people agents act for, not only to repositories.
  - Rotation reminders and expiry.
