# 0029: Bree installs on Kubernetes, against a platform contract, starting with a one-node appliance

**Status:** Proposed, 2026-12-06.

## Context
- **An install is a company's own Bree.** Companies run Bree inside their organization ([ADR 0031](0031-license-apache.md)). A Bree we host would be one more install, not a different product. So how Bree is deployed is a product question: what a company needs, what it runs, and what it keeps running.
- **Bree already depends on Kubernetes.**
  - Agent Substrate is built on it: workers are pods, `WorkerPool` and `SandboxConfig` are custom resources, `atelet` is a DaemonSet that drives checkpoints on each node, and the sandbox runtime runs in privileged worker pods.
  - The builder creates its executors as pods through the Kubernetes API ([ADR 0023](0023-build-executor.md)).
  - The egress and git gateways are cluster services in the sandboxes' network path.
- **What differs between companies is everything around Kubernetes:** where Postgres runs, where snapshots and images are stored, how keys are protected, how workloads get cloud identities, and how the internet reaches the install.
- **Substrate documents kind and GKE only.** It stores snapshots in any S3-compatible store and accepts a Postgres it doesn't manage (bring-your-own, by connection strings). Running it on EKS or on k3s is ours to prove.
- **Our first cloud is AWS,** but companies run on others, and some want to try Bree before they commit a cluster to it.

## Decision

### Kubernetes is the only target
- **An install is a Kubernetes cluster running Bree.** No other platform runs Substrate: ECS, Fargate and serverless platforms don't give the node control gVisor and checkpoints need, and a VM without Kubernetes can't run sandboxes.
- **Small installs are still Kubernetes:** a one-node cluster on one VM (below), not a separate way to run Bree.

### One package, a platform contract, a module per cloud
- **Bree's package is cloud-neutral:** the core, the gateways, the builder and Substrate, installed with one command and configured with one file. It names what it needs from the platform, and never a cloud's own service.
- **The platform contract** is what an install must be given. Each capability has an in-cluster default that the appliance uses, and a cloud's managed service where there is one:

| Capability | Appliance default | AWS |
|---|---|---|
| Kubernetes with privileged pods and cgroup v2, and nodes for workers | k3s on one VM | EKS, with a node group for workers |
| Postgres, for Bree and Substrate (separate databases and roles) | CloudNativePG, one instance | RDS Multi-AZ or Aurora, with a synchronous standby |
| Backups of Postgres | CloudNativePG's WAL archive and base backups to an S3-compatible store off the VM | The managed service's own |
| S3-compatible object storage for snapshots and build caches | RustFS in the cluster | S3 |
| An OCI registry for environment images: the builder pushes, Substrate's `atelet` pulls | A registry in the cluster, reachable only by the builder, its executors and `atelet` | ECR |
| The key that wraps organizations' data keys ([ADR 0012](0012-org-runtime-and-secrets.md)) | The `local` keyring: the install key, from a Kubernetes Secret | A KMS keyring (not built yet) |
| Workload identity, so no pod holds a static cloud key | Not needed: nothing in the cluster calls a cloud | EKS Pod Identity |
| A public HTTPS entry for webhooks, sign-in and Slack | k3s's ingress with a certificate from Let's Encrypt, or the company's own proxy | A load balancer with an ACM certificate |
| Logs and metrics | VictoriaLogs and Prometheus in the cluster | The same, or the company's own, fed by OpenTelemetry |

- **A module per cloud creates the platform** (Terraform or OpenTofu) and hands the package its values. AWS is first. A company on another platform meets the contract by hand, from the same table.
- **The package and the modules live in a project repo, `bree-infra`,** listed in `config/repos.yml`. It builds no images: each component's repo publishes its own to `ghcr.io/breehq`, built natively for amd64 and arm64, signed and with provenance, and `bree-infra`'s `release.yaml` pins them. A tag on `bree-infra` is a Bree release.
- **Kubernetes 1.37 or later.** Substrate needs pod certificates and cluster trust bundles, GA in 1.37; earlier versions have them only behind feature gates a managed cluster may not open.

### The appliance comes first
- **The appliance is one Linux VM running k3s and the whole install.** It's for evaluations and small teams, and it's how we prove the package before EKS.
- **It isn't highly available, and says so.** The VM is a single point of failure. ADR 0028's synchronous-standby requirement has nothing to apply to: with one Postgres there's no failover to lose commits in, and a Postgres restart is caught by the epoch guard.
- **Backups leave the VM by default.** An install without an off-VM backup target warns at every start. A lost disk with no backup loses the install.
- **The core runs two replicas even on one node,** so an upgrade hands coordinators over instead of dropping them ([ADR 0028](0028-coordinator-ownership.md)).
- **Sandboxes use gVisor,** which needs no nested virtualization and runs on any cloud VM. MicroVMs wait for a company that asks and hardware that allows them.
- **Sizing starts at 16 vCPU and 64 GB.** The number of workers is the knob: each worker holds one running sandbox, and suspended sandboxes hold none.
- **Substrate goes in with its own installer,** in its in-cluster shape: its Postgres, snapshot storage and telemetry in the cluster. Its other shape is GKE's; EKS needs one of our own.
- **One command builds it from nothing on k3d** (`appliance/appliance up`), from released images or from local checkouts, and CI does that for every change to `bree-infra`. The dev cluster becomes the same install, so the install path is what we run every day.

### Then EKS
- **The same package on EKS, with the AWS module,** after the appliance works. Substrate on EKS is proven there first: IAM for `atelet` and the API server, its CSI drivers, and node images for gVisor.

## Consequences
- **One install path to test,** at every size. The contract is the seam: an appliance and an EKS install differ only in the values the platform hands the package.
- **The appliance's install key is only as safe as the VM's disk.** Without a KMS, it sits beside the secrets it protects. That's acceptable for an evaluation, and the docs say so.
- **We carry Substrate on platforms Google doesn't document.** k3s and EKS are ours to keep working across Substrate upgrades, with our own install tests.
- **Moving from the appliance to a cluster is a migration:** a Postgres restore, and snapshots copied to the new store. We document it; we don't automate it until someone needs it.
- **Open:** whether Substrate runs on k3s unchanged; whether Bree and Substrate share one CloudNativePG cluster; how upgrades are delivered (a command, an operator, or GitOps).
