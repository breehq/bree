# Spike 0007: Uploading local files by content

**Date:** 2026-11-26 · **Machine:** a NixOS microVM (24 vCPU, NVMe-backed virtio disk) · **Code:** `dev/spikes/0007-cas-upload/` at 9fec959 (since removed)

## Question
The CLI runs builds from uncommitted local files without a push. If it describes the working tree by content (path to sha256) and uploads only the blobs the server lacks, what does that cost on real repositories?
- Hashing, cold and with a stat cache like git's index.
- The size of the manifest.
- What a one-file edit uploads.
- What a second session (another clone, another laptop) uploads.

## Setup
- **Listing:** files as git sees them (`git ls-files --cached --others --exclude-standard`), so tracked plus untracked and minus ignored.
- **Hashing:** sha256, in parallel across cores.
- **Stat cache:** reuses a hash when size, mtime and inode match, and the file didn't change as the cache was written (git's "racy" rule).
- **Server:** stood in for by a file of known hashes. Nothing was uploaded or copied.
- **Note on cold hashes:** the files were likely in the page cache, so a laptop with a cold disk reads slower than the "cold" column suggests.

## Results

| Repository | Files (unique blobs) | Bytes | List | Hash, cold | Hash, warm | Manifest (gzip) | One-file edit uploads |
|---|---|---|---|---|---|---|---|
| bree-core | 182 (182) | 0.55 MB | 38 ms | 7 ms | 1 ms | 18 KB (8.5 KB) | — |
| A Rails app | 3,992 (3,908) | 50 MB | 235 ms | 153 ms | 7 ms | 607 KB (187 KB) | — |
| Kubernetes | 32,100 (24,675) | 276 MB | 125 ms | 188 ms | 40 ms | 4.4 MB (1.2 MB) | 1 blob, 4.2 KB |
| A repo with large files | 547 (532) | 136 MB | 37 ms | 88 ms | 3 ms | 65 KB (24.5 KB) | — |

A second session, with no stat cache but with every blob already on the server, uploaded **nothing** for every repository. It re-hashed in the cold times above.

## What this means
- **Hashing the tree is cheap.** It takes milliseconds with a stat cache and well under a second cold, even for Kubernetes. Content-addressing the upload costs nothing a person would notice.
- **Uploads shrink to what's new.** An edit uploads its own bytes. A teammate or a second worktree uploads nothing that anyone in the organization already uploaded. Duplicate files within a repository upload once: Kubernetes has 32,100 files but 24,675 distinct blobs.
- **No size cap, no git required.** Any directory works, committed or not. The tree's digest names the snapshot of the source, so builds and caches can refer to exactly what was built.
- **The flat manifest is the one thing that doesn't scale.** Kubernetes's is 1.2 MB gzipped on every run. Use a Merkle tree of directories instead, like git's trees: each directory node is itself content-addressed, so an edit sends its blob plus the changed directory nodes on its path, a few hundred bytes. The server asks for only the nodes it lacks.
- **Blobs belong to an organization.** The server deduplicates within an organization, never across organizations: a hash must not reveal that another tenant has a file. The blob store is per org, like the registry and the build cache.

## Still to measure
- Real network transfer to the cluster, and the server's "which do you lack?" round trips with a tree manifest.
- Hashing on a laptop disk with a cold page cache.
- Large binary files: chunking (content-defined, for files that change in place) against whole-file blobs.
- Materializing a tree on the builder from the blob store: hardlinks from a local cache against copies.
