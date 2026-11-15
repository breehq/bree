# 0003: How sandbox size affects suspend and resume

**Date:** 2026-11-15 · **Substrate:** v1.0.0 · **Class:** microVM (Kata on Cloud Hypervisor 53), 2 vCPU, 6 GiB guest · **Cluster:** single-node kind inside a VM, so **the microVM guest is nested (L2)**
**Tooling:** `bree-substrate/bench/` (`ballast` workload, `run`, `matrix`) · **Raw data:** `bench/out/ballast-microvm-255d1eca-6144m.jsonl`, 40 runs, all verified intact

The workload fills memory and disk by exact amounts, then suspends synchronously. It resumes either from the node's local copy (**local**) or after `revert`, so the snapshot downloads from object storage (**remote**). Times are averages of 2 runs.

| Workload | Snapshot | Suspend | Resume, local | Resume, remote | Until fully warm ¹ |
|---|---|---|---|---|---|
| Idle | 0.2 GB | 0.8 s | 0.4 s | 0.7 s | — |
| 512 MB memory | 0.7 GB | 2.9 s | 0.7 s | 2.1 s | 5.7 s |
| 1 GB memory | 1.2 GB | 4.7 s | 0.8 s | 3.1 s | 11.0 s |
| 2 GB memory | 2.2 GB | 8.5 s | 1.6 s | 5.9 s | 21.7 s |
| 2 GB memory, compressible | 2.2 GB | 4.8 s | 1.4 s | 4.7 s | 21.8 s |
| 4 GB memory | 4.3 GB | 21.5 s | 3.0 s | 11.2 s | 43.5 s |
| 1 GB of files (rootfs) | 2.2 GB | 8.5 s | 1.2 s | 5.8 s | 13.1 s |
| 4 GB of files (rootfs) | 8.4 GB | 48.3 s | 9.5 s | 25.1 s | 53.9 s |
| 1 GB of files (durable volume) | 2.2 GB | 8.6 s | 1.4 s | 5.3 s | 13.1 s |
| 4 GB of files (durable volume) | 8.4 GB | 49.1 s | 13.8 s | 28.2 s | 53.3 s |

¹ Time to read back every byte of memory and files after resume. It is **inflated by nested virtualization**: each first touch of a guest page costs about 43 µs to rebuild the second-level page table through the outer host, which gives about 95 MB/s, against about 1.3 GB/s before the suspend. On bare metal this should largely go away.

The first request after resume took about 0.06 s in every case.

## gVisor (same matrix, same cluster)

**Raw data:** `bench/out/ballast-gvisor-0039a152-6144m.jsonl`, 40 runs, all verified intact. gVisor isn't affected by the nested-virtualization penalty.

| Workload | Snapshot | Suspend | Resume, local | Resume, remote | Until fully warm |
|---|---|---|---|---|---|
| Idle | **1 MB** | 0.5 s | 0.12 s | 0.15 s | — |
| 512 MB memory | 0.5 GB | 2.7 s | 0.16 s | 1.4 s | 0.4 s |
| 1 GB memory | 1.0 GB | 4.6 s | 0.23 s | 2.4 s | 0.9 s |
| 2 GB memory | 2.1 GB | 9–10 s | 0.23 s | 4.2 s | 1.9–2.3 s |
| 2 GB memory, compressible | 2.1 GB | 3.2 s | 0.31 s | 2.5 s | 2.0 s |
| 4 GB memory | 4.1 GB | 21 s | **0.23 s** | 7.8 s | 4.1–4.7 s |
| 1 GB of files (rootfs) | 1.0 GB | 4.8 s | 0.08 s | 2.5 s | 2.0–2.3 s |
| 4 GB of files (rootfs) | 4.1 GB | 22 s | 0.23 s | 7.9 s | 11 s |
| 1 GB of files (durable dir) | 1.0 GB | 5.4 s | 0.17 s | 2.4 s | 1.7–2.3 s |
| 4 GB of files (durable dir) | 4.1 GB | 22 s | 0.25 s | 8.4 s | 9–10 s |

### gVisor findings

- **Local resume is flat, at 0.1–0.3 s from idle to 4 GB.** Restore is lazy: the sandbox runs immediately, and pages load in the background or on first touch.
- **Warm-up costs about 1 s per GB of memory** (about 2.5 s per GB for files). That's roughly 10× better than nested microVM.
- **Files aren't double-counted.** Snapshot size tracks the data (1 GB of files gives a 1 GB snapshot), unlike microVM's page cache plus disk.
- **An idle sandbox snapshots to about 1 MB,** so the agent's own footprint is tiny.
- **A remote resume still scales with size,** at about 0.55 GB/s: the whole snapshot downloads before restore starts. Keeping sandboxes on their node (which node-local volumes need anyway) makes most resumes local.
- **Suspend runs at about 0.2 GB/s regardless of class.** An async suspend keeps it off the user's path.

## Comparison and conclusion

| 4 GB of memory | gVisor | microVM (nested) |
|---|---|---|
| Resume, local | **0.23 s** | 3.0 s |
| Resume, remote | 7.8 s | 11.2 s |
| Until fully warm | **~4.5 s** | ~43 s |

On gVisor, sandbox size barely affects time-to-first-response when the snapshot is node-local. Size costs suspend time, node disk, and remote moves. That favors **gVisor as the default class**, and one sandbox per session, with sandboxes kept on their node.

## microVM findings

- **Snapshot size drives everything.** Suspend runs at roughly 0.2–0.25 GB/s. Local resume costs about 0.4 s plus 0.6–1.6 s per GB. Remote resume adds the download, about 0.25 GB/s with single-threaded zstd decode.
- **Files count twice.** A file written in the guest sits in the guest's page cache *and* on disk, so 4 GB of files makes an 8.4 GB snapshot. Dropping the guest's page cache before suspend should roughly halve file-heavy snapshots. Not yet tested.
- **Compressible memory** suspends about 40% faster and downloads faster. It doesn't change local resume or warm-up.
- **Durable volume vs rootfs** makes little difference at this scale.
- **No limits hit.** The largest case (8.4 GB) suspended in about 49 s, well inside atelet's 5-minute checkpoint deadline.
- **The `kubectl ate proxy` dev tool gives up on a wake after 10 s,** so large remote resumes have to go through an explicit `ResumeActor`. The router itself waits.

## What this means for Bree

A sandbox that holds an application (databases, services, build caches, gigabytes of files) can't resume as fast as one that holds only the agent. Keep the conversational path small: the agent's sandbox stays lean, and application environments run in separate sandboxes that resume on demand. See ADR 0008 (proposed).

## Still to measure

- **gVisor**, which restores lazily (blocked on eldar-os#21). Expected to resume in close to constant time and pay per page touched, without the nesting penalty.
- **microVM on bare metal** (short-lived rented hardware) for the true warm-up cost.
- **Real model turns** in a lean agent sandbox.
