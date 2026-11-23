# 0004: Real model turns on gVisor

**Date:** 2026-11-23 · **Substrate:** v1.0.0, gVisor class, 2 vCPU / 2 GiB per actor · **Image:** as in [0002](0002-runner-on-substrate.md) · **Cluster:** as in [0001](0001-substrate-smoke.md) · **Script:** `bree-substrate/bench/turns <claude-code|codex> [reps]`

**Status: partial.** Both dev credentials were invalid when this ran (the Claude setup token was revoked, and the OpenAI key returned 401), so no turn reached a model. The resume path was measured anyway: every failure came back from the provider through the egress gateway.

## Cases

1. **First turn** on a new actor, which starts suspended from the template's golden snapshot.
2. **Remember:** a code word, and a file `notes.md` holding it. Then a suspend.
3. **Recall** after the resume: the word from the conversation (without reading files), then the file's contents.
4. **Resume cycles:** suspend, then a one-word turn, repeated.

## Results so far (Codex, invalid key)

| | First turn (from golden) | After a suspend (3 cycles) |
|---|---|---|
| Session ready (resume + harness check) | 0.70 s | 0.20–0.26 s |
| Turn accepted | 0.71 s | 0.21–0.27 s |
| First harness event | 0.74 s | 0.26–0.32 s |

For comparison, on microVM (nested) the same path took 0.7–0.9 s to accept a turn after a suspend. Claude's first turn on gVisor had its session ready at 1.75 s and its first event at 1.94 s.

**So the runner and a live harness answer within about 0.3 s of a resume on gVisor.** A small front-agent sandbox meets the sub-second target before the model's own latency.

## Still to run

With valid credentials: the model's time to first token on both harnesses, and the recall case, which tests that a session continues after a suspend.
