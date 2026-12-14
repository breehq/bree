# First goal: one session that survives a suspend

Prove the platform bet before the core exists. A script stands in for the core.

**Status:** done. The results are in [spike 0002](spikes/0002-runner-on-substrate.md) (the path, both harnesses, no credential in the sandbox), [0003](spikes/0003-resume-vs-size.md) (resume time and snapshot size) and [0004](spikes/0004-real-turns.md) (real model turns). The core has since replaced the script.

## The scenario

For **both** Claude Code and Codex, on the local dev cluster (`bin/dev up`):

1. **Create** a sandbox from a Bree sandbox image containing the harness, its ACP adapter and a prototype runner.
2. **Prompt** it through Substrate's router, for example "create `notes.md` with three ideas", and stream the ACP output back.
3. **Suspend** it explicitly.
4. **Send a follow-up through the router,** so the request itself resumes the sandbox: "what's in `notes.md`? Add a fourth." This proves that both the conversation and the files survived.
5. **No credential in the sandbox.** The harness holds a placeholder, and the model API key is injected at the egress gateway.

## What we measure

- Resume time (request sent until the runner answers), warm and after a cold boot
- Time to first token and until the agent is idle, for a trivial message and a tool-using one
- Snapshot size and suspend time

Results go in `docs/spikes/`, with the cluster's specs and the versions used.

## What it settles

- Whether Substrate fits a conversational agent (ADR 0006)
- The runner's shape and its protocol
- Whether both harnesses work with injected credentials (ADR 0003)
- The harness-only latency bet (ADR 0001)
- The runner's language

## Steps

1. Dev cluster: kind plus Substrate, from the home repo (`bin/dev`).
2. The Substrate counter demo running on it, as a smoke test.
3. Sandbox image in `bree-substrate`: base tools, both harnesses and their ACP adapters, and the runner.
4. Prototype runner in `bree-runner`.
5. Egress policy with model-API credential injection, using the bundled Kubernetes Secrets provider first and `bree-egress` later.
6. Driver script and measurements.
