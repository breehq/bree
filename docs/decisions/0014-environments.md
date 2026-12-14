# 0014: Environments

**Status:** Superseded by 0019, 2026-11-27: environments come from repositories, not organizations. Was accepted 2026-11-26, amending 0012 (an organization's runtime).

## Context
- Under 0012, an organization has one runtime: one atespace and one actor template, which all its agents start from. Real teams need more than one kind of workspace: different stacks, different services, a repository with two apps.
- A git repository usually has one environment. That's typical, not a rule, so we don't build it in.
- Repositories aren't modeled yet. Environments have to stand on their own until they are.

## Decision
**An environment is a definition of a workspace, owned by an organization.** It has:
- a name, unique within the organization;
- the spec its workspaces start from (today, the install's sandbox spec);
- its own template, built and tracked like 0012's runtime: `provisioning`, `ready` or `failed`.

An organization has any number of environments. A repository will have any number too, so the link is one-to-many from the start.

**A workspace is an instance of an environment.** It's the sandbox a task agent works in (0008), started from its environment's template. "Environment" names the definition and "workspace" the running copy, and the two words don't mix.

**Each task runs in exactly one environment, named when it starts:**
- Bree names it in `start_task`.
- If the organization has one environment, that's the one.
- If it has several and none is named, the core refuses and lists them. It doesn't guess.
- An organization with no ready environment can't start tasks, and the error says what to fix.

**Front agents don't run in an environment.** They have no workspace (0008). The organization keeps 0012's runtime, its atespace and a small template, for its front agents only.

**Templates are shared by spec.** A template's name is the digest of its spec. Environments with the same spec use one template, built once. When an environment's spec changes, a new template is built while the old one keeps serving.

**A new organization gets a `default` environment.** Owners create, list and retry environments from the CLI (`bree environments`), and the API and MCP expose the same operations.

## Consequences
- **Tasks record their environment.** Each task stores its environment, and the task agent's workspace starts from that environment's template.
- **Readiness is the sum of three things.** An organization is ready for work when its front runtime is ready, it has model access, and at least one of its environments is ready.
- **Repositories plug in later.** An environment will gain an optional repository, and a repository will have environments. Neither needs the other to exist.
- **Open:**
  - ~~Per-environment specs (an image, a devcontainer, setup steps, resources).~~ Resolved for `.bree` definitions by [0016](0016-environment-builds.md); other kinds come later.
  - Deleting an environment that tasks still use.
