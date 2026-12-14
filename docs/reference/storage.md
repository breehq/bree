# Storage for sandboxes: findings

Researched 2026-11-15 against Agent Substrate v1.0.0 source (paths relative to that checkout) and public sources. Needs: native I/O for tests, builds, servers and databases; resume in about 1 s; no file syncing (the agent works on the files directly).

## Substrate's external volumes today (preview `ExternalVolumes`)

- **Full detach and reattach on every suspend and resume,** whatever node the sandbox resumes on.
  - Suspend: NodeUnpublish, NodeUnstage, then ControllerUnpublish (`workflow_suspend.go:118-127`, `internal/volume/csi/plugin.go:317-354`). A TODO in the code (#2734) says async suspends shouldn't detach.
  - Resume: CreateVolume if needed, then ControllerPublish, then NodeStage and NodePublish (`workflow_resume.go:99-125, 655-700`).
- **Topology is ignored.** CreateVolume sends no topology requirement and discards `AccessibleTopology` (`plugin.go:168-193`), and the volume is created before a worker is chosen. So zonal disks can land in the wrong zone, and node-local volumes on the wrong node. Safe only on a single node.
- **Volumes are mounted as filesystems with SINGLE_NODE_WRITER access; raw block is not supported.** One volume per sandbox, deleted with it. Never part of a snapshot.
- **gVisor:** external volumes are plain bind mounts in runsc's default *shared* mode, which keeps revalidating file metadata against the host. *Exclusive* mode is safe when only the sandbox writes the files, and enables aggressive caching. Substrate doesn't set it.
- **microVM:** volumes go through the guest's single virtio-fs share (`cmd/ateworker-microvm/csi.go:38-48`; virtiofsd `--cache=auto --thread-pool-size=1`, no DAX). Expect metadata-heavy work (npm install, `git status`) to be clearly slower than native.

## Options

| Storage | I/O | Attach | Scale limit | Verdict |
|---|---|---|---|---|
| NFS and other network file systems | Slow for builds and `node_modules` | Fast | — | **Ruled out** (performance) |
| Cloud block (EBS, PD/Hyperdisk, Azure Disk) | Native | Seconds at the median, tens of seconds at the tail; rate-limited | 25–128 attachments per VM | **Ruled out** (attach latency with detach on every cycle) |
| Node-local NVMe via CSI (TopoLVM, OpenEBS LocalPV-LVM/ZFS) | Native | A local mount (ms) | Node disk | **Most promising**, but the sandbox is tied to its node |
| Longhorn and other replicated block | Below raw NVMe even on v2 | — | — | Not native enough |

## Most promising design: node-local volumes, pinned sandboxes, object storage as the off-node copy

- **The volume:** each sandbox's heavy state (repo, `node_modules`, build caches, database files) lives on a node-local volume. OpenEBS LocalPV-ZFS is preferred for snapshots and `zfs send`.
- **Pinning:** a sandbox resumes on its node, so the attach is only a mount.
- **Moving between nodes** (for rebalancing, drains or node loss): ship the volume to object storage, incrementally (for example `zfs send`), and restore it elsewhere. No off-the-shelf tooling does this. Lazy restore of a volume after a move is an open problem.
- **Substrate changes needed,** to be proposed upstream, not forked:
  1. Topology-aware volume creation and scheduling.
  2. No detach on suspend when the sandbox will resume on the same node (#2734).
  3. Exclusive file-access mode for external volumes on gVisor.
  4. An evacuate path that ships a pinned sandbox's volume off-node.

## To benchmark next

1. Resume time with a node-local volume, broken down into mount and attach phases.
2. `npm install`, `git status` on a large repo, a build, and `pgbench`: native vs gVisor shared vs gVisor exclusive (vs Kata virtio-fs for reference).
3. Incremental `zfs send` of a 5–20 GB workspace to object storage, and restore time.
