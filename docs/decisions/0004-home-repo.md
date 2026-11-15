# 0004: Separate repos, joined by a home repo

**Status:** Accepted, 2026-11-15

## Context
Bree has components with different languages, release cycles and eventually different access needs: the core, the runner, infrastructure and possibly SDKs. A monorepo couples their CI, permissions and history. Fully separate repos lose the shared place for docs, decisions and cross-repo tooling.

## Decision
Each project is its own repository. `benjaminwood/bree` is the home repo. It holds the vision, the architecture, the decisions, the agent instructions and a manifest (`config/repos.yml`). `bin/bootstrap` uses the manifest to clone every project into a gitignored directory at the home repo's root.

## Consequences
- A change that spans repos ships as linked PRs, one per repo.
- Interfaces between repos are versioned contracts, starting with the core–runner protocol.
- Architecture-level docs live only in the home repo. Each project's own docs cover only that project.
