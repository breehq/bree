# 0004: Real model turns on gVisor

**Date:** 2026-11-23 · **Substrate:** v1.0.0, gVisor class, 2 vCPU / 2 GiB per sandbox · **Image:** as in [0002](0002-runner-on-substrate.md) · **Cluster:** as in [0001](0001-substrate-smoke.md) · **Script:** `bree-substrate/bench/turns` (removed with the Kubernetes Secrets stand-in, ADR 0012; turn benchmarks now go through the core)

**Status:** Claude Code done. Codex is paused: its dev key returned 401, so its turns never reached the model, but they did measure the resume path, since each 401 came back from the provider through the egress gateway.

## Cases

1. **First turn** on a new sandbox, which starts suspended from the template's golden snapshot.
2. **Remember:** a code word, and a file `notes.md` holding it. Then a suspend.
3. **Recall** after the resume: the word from the conversation (without reading files), then the file's contents.
4. **Resume cycles:** suspend, then a one-word turn, repeated.

## Claude Code (real turns)

| | First turn (from golden) | Remember | Recall (after a suspend) | After a suspend (3 cycles) |
|---|---|---|---|---|
| Session ready (resume + harness check) | 1.57 s | 0.07 s (warm) | 0.26 s | 0.27–0.28 s |
| Turn accepted | 1.58 s | 0.08 s | 0.27 s | 0.28–0.29 s |
| First harness event | 1.69 s | 1.11 s | 1.87 s | 1.44–1.51 s |
| First text | 2.92 s | 4.94 s | 2.69 s | 1.44–1.51 s |
| Turn complete | 2.94 s | 4.95 s | 2.70 s | 1.45–1.53 s |

- **A session continues after a suspend.** The recall turn answered `thistle-24471 thistle-24471`: the code word from the conversation, and the contents of the file it wrote before the suspend.
- **From suspended to a one-word answer in about 1.5 s,** of which about 0.28 s is resume and harness check. The rest is the model.
- **The first turn on a new sandbox costs about 1.3 s more,** for the harness's start and the session's creation. The core can hide it by creating a front agent's sandbox and session before the first message arrives.

## Codex (invalid key: resume path only)

| | First turn (from golden) | After a suspend (3 cycles) |
|---|---|---|
| Session ready | 0.70 s | 0.20–0.26 s |
| Turn accepted | 0.71 s | 0.21–0.27 s |
| First harness event | 0.74 s | 0.26–0.32 s |

## Conclusion

On gVisor, a sandbox with a live harness is ready for a turn about 0.3 s after a resume, against 0.7–0.9 s on nested microVM. A small front-agent sandbox meets the sub-second target, and what people wait for is the model.

## Still to run

Codex with a valid key, including the recall case.
