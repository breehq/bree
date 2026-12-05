# 0027: Bree is licensed under PolyForm Shield

**Status:** Accepted, 2026-12-03. The repositories went public under it on 2026-12-04. Future releases can be relicensed; what's already published keeps this license.

## Context
- Bree is meant to be run by the teams that use it, on their own clusters, and to replace hosted products that do the same job. Teams need to read, run and change its code to trust it.
- No one else should be able to take Bree and sell it, hosted or self-hosted, as their own product.
- The code should not become open source later. That rules out the Functional Source License and the Business Source License, which convert each release to an open source license after two and at most four years.
- The Elastic License 2.0 never converts, but it only forbids offering the software as a hosted or managed service. A company could still fork Bree and sell it to be self-hosted.
- The repositories had no license, so no one but the copyright holder had any right to the code.

## Decision
- Every Bree repository is licensed under [PolyForm Shield 1.0.0](https://polyformproject.org/licenses/shield/1.0.0), in `LICENSE.md`, with the required notice `Copyright 2026 Benjamin Wood`.
- Anyone may use, change and run Bree for any purpose except providing a product that competes with it, or with any product the licensor provides using it.
- Code vendored from others keeps its own license and notices: Agent Substrate's `credprovider.proto` in bree-egress, and the code generated from it, stay under Apache 2.0.

## Consequences
- Companies can run and change Bree for themselves, and consultants can help them. Building a competing product from it, in any form, isn't allowed.
- PolyForm Shield is source-available, not open source, and less familiar to legal teams than the Elastic License. Some will ask questions before approving it.
- "Competes with" is a judgment, not a bright line.
- The copyright holder can relicense future releases at any time. Commits made under this license keep it: if the final license is stricter, publish without this history.
- Outside contributions will need a contributor agreement before they can be accepted, so the code can stay under one owner's license.
