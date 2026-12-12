# 0031: Bree is licensed under the Apache License 2.0

**Status:** Accepted, 2026-12-12. Supersedes 0027 (PolyForm Shield). Releases from this commit on are Apache-2.0; what was published under 0027 keeps that license.

## Context
- **Bree is a community project.** Companies run it themselves, and their engineers should be able to contribute to it the way they contribute to any other upstream project.
- **PolyForm Shield got in the way of that.** It's source-available, not open source, and legal teams don't know it. It licenses only outward, so keeping one owner's license meant a contributor agreement for every outside contribution ([0027](0027-license.md)).
- **Every commit so far is Benjamin Wood's,** so the license can change without anyone else's permission.
- **What's worth protecting is the project, not a monopoly on its code:** the name, the maintainers and the community.

## Decision
- Every Bree repository is licensed under the [Apache License 2.0](https://www.apache.org/licenses/LICENSE-2.0), in `LICENSE`, with a `NOTICE` reading `Copyright 2026 Benjamin Wood`.
- **Contributions come in under the same license,** by section 5 of the license. There's no contributor agreement.
- **"Bree" is a trademark of Benjamin Wood.** The license grants no right to the name (section 6): a fork can use the code, not the name.
- Images carry `org.opencontainers.image.licenses=Apache-2.0`, and CLI releases ship `LICENSE` and `NOTICE`.
- Code vendored from others keeps its own license and notices, as before: Agent Substrate's protos in bree-core and bree-egress are Apache-2.0 too.

## Consequences
- Anyone may use, change, run and sell Bree, including as a competing product under another name. Bree's protection is its name, its maintainers and its community.
- Every contributor grants a patent license for their contributions, and anyone who sues claiming Bree infringes a patent loses theirs.
- Legal teams approve Apache-2.0 routinely; companies can contribute under their usual open source policies.
- Versions published under 0027 stay PolyForm Shield for anyone who has them.
