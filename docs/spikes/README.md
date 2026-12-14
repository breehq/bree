# Spikes

Experiments that answer one question each, with their numbers. Numbered, never renumbered.

| Spike | Question |
|---|---|
| [0001](0001-substrate-smoke.md) | Does Agent Substrate run in our dev cluster, and how fast does a small sandbox resume? |
| [0002](0002-runner-on-substrate.md) | Does the runner drive both harnesses end to end on Substrate, with no credentials in the sandbox? |
| [0003](0003-resume-vs-size.md) | How does sandbox size (memory and files) affect suspend and resume? |
| [0004](0004-real-turns.md) | How long do real model turns take from a suspended sandbox, and does a session continue after a suspend? |
| [0005](0005-buildkit-environment-builds.md) | Can an environment, a DAG of steps with declared inputs, compile to BuildKit and cache the way we want? |
| [0006](0006-warm-postgres.md) | Can a workspace start from a Substrate snapshot with PostgreSQL running and seeded, and how fast? |
| [0007](0007-content-addressed-upload.md) | What does it cost to upload local files by content, sending only what the server lacks? |
| [0008](0008-service-containers.md) | Can a service run as a sibling container from its own unmodified image, and survive snapshots and forks? |

## Open performance questions

Paused until we have a **non-nested environment**: a bare-metal Linux machine with KVM at L1, NVMe, about 8 cores and 16 GB. The dev cluster runs inside a VM, so KVM guests are nested there and pay about 43 µs on the first touch of each page after a restore (spike 0003). Every measurement below should also run natively on that same machine, as the baseline.

What we haven't tested, roughly in priority order:

1. **Workspace I/O vs native.** The requirement is native-level speed for tests and web servers ([ADR 0008](../decisions/0008-front-agents-and-task-agents.md)). Time `npm install`, `git status` on a large repo, a real test suite, a dev server's rebuild after an edit, and `pgbench`. Run each natively, on gVisor with shared file access, on gVisor with exclusive file access, and on microVM (virtio-fs and a block device). This decides whether workspaces run on gVisor or need microVMs, and so bare-metal nodes.
2. **File watching on gVisor.** Dev servers rely on inotify. Check that it works on volumes and the root file system, and how fast changes are seen.
3. **microVM warm-up on bare metal.** Spike 0003's microVM warm-up (about 11 s per GB) is mostly the nesting penalty. Measure the real cost.
4. **Resume with a node-local volume.** Substrate's preview external volumes, backed by a node-local CSI driver (OpenEBS LocalPV-ZFS). Break the resume into attach, mount and restore. Substrate detaches and reattaches the volume on every cycle today (#2734), so measure what that costs.
5. **Shrink before suspend.** Stop app processes and drop caches, then suspend. Measure the snapshot size, the resume, and the time to bring the app back up, against suspending it running.
6. **Moving a workspace between nodes.** Incremental `zfs send` of a 5–20 GB volume to object storage, and the restore time on another node.
7. **Density and contention.** Many sandboxes per node, many simultaneous resumes (for example 50 at once), and resume time while neighbors are busy with builds.
8. **Front-agent resume on another node.** A small sandbox downloaded from object storage, on real network and storage.

## Open functional questions

These run in the dev cluster.

1. **Moving a workspace by changing its template.** Today a move copies the agent's own work into a fork of the new build ([ADR 0022](../decisions/0022-agents-change-their-environment.md)). Instead, keep `/workspace` on a `durableDir` volume, suspend the sandbox, `UpdateActor` it to the new build's template (same volumes and snapshot location) and resume. Answer:
   - Does a warm tag's volume content reach its forks, and how does a volume over `/workspace` sit with the inputs and warm outputs the build bakes into the image?
   - The resume cold-boots: how long until the harness and the environment's services are back, and how do services whose data the warm stage seeded get it again?
   - What does each suspend and cross-node resume cost per GB of workspace, against the rootfs today (spike 0003: about 0.2 GB/s to snapshot, 0.55 GB/s to download)?
   - Can a failed first run still move back, when the old template's rootfs is gone?

The tools are in `bree-substrate/bench/`: the ballast workload, `run` and `matrix`. Storage options and the Substrate changes we'd propose upstream are in [reference/storage.md](../reference/storage.md).
