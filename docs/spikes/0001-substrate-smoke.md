# 0001: Substrate smoke test on the local dev cluster

**Date:** 2026-11-15 · **Substrate:** v1.0.0 · **Cluster:** kind (Kubernetes 1.37.0), one node, on rootless Docker in a NixOS microVM (24 vCPU, 48 GB) · **Workload:** Substrate's `counter` demo (a tiny Go HTTP server)

## Result

| Sandbox class | Outcome |
|---|---|
| **microVM** (Kata on Cloud Hypervisor, KVM) | Works: golden snapshot, create, suspend, resume on request, state preserved |
| **gVisor** (`runsc`) | Blocked: `runsc create` needs the `cpuset` cgroup controller, which systemd doesn't delegate to user managers by default; the host has to delegate it |

## microVM measurements

The counter has a small memory footprint, so these are a **floor**, not a prediction for Claude Code or Codex.

| What | Time |
|---|---|
| First request, waking from the golden snapshot | 0.54 s |
| Request to a running sandbox | 0.06 s |
| Request to a suspended sandbox, which resumes it (6 runs) | **0.20–0.29 s** |
| `SuspendActor`, asynchronous | ~0.2 s |
| `SuspendActor`, synchronous (snapshot in object storage) | ~0.8 s |

Request times are end to end through `kubectl ate proxy`, which adds a hop. Suspend times subtract a 0.41 s baseline for `kubectl ate` startup and port-forwarding, so they're approximate.

After every resume, the memory, file and rootfs counters all continued from where they were. `GetActor` showed SUSPENDED after each suspend and RUNNING after the request.

## Takeaways

- The architecture's premise holds for a small workload: a request resumes a suspended sandbox in about a quarter of a second, with full state.
- The real test is a harness with a large memory footprint (Claude Code on Node uses hundreds of MB). That's the first goal's measurement.
- We have two isolation classes to compare: gVisor once delegation is fixed, and microVM, which already works.
