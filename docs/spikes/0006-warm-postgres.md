# Spike 0006: Workspaces that start with PostgreSQL running and seeded

**Date:** 2026-11-26 · **Substrate:** v1.0.0, gVisor class, 2 vCPU / 2 GiB per sandbox · **Cluster:** as in [0001](0001-substrate-smoke.md) · **Code:** `dev/spikes/0006-warm-postgres/` at 9fec959 (since removed)

## Question
Can a workspace start from a Substrate memory snapshot with PostgreSQL already running and seeded? How fast?

We tested two ways to produce that snapshot:
- **Golden:** seed while the template's golden snapshot is built.
- **Warm tag:** seed in a running sandbox, then tag its snapshot and fork workspaces from the tag.

## Setup
- **Image:** Alpine with PostgreSQL 17 and a small Go helper (`main.go`). The helper initializes and starts Postgres, with dynamic shared memory in files because `/dev/shm` is small under gVisor. It serves four endpoints:
  - `/healthz`: the wakeup probe;
  - `/seed`: 200,000 rows plus an index, then `CREATE DATABASE app_template TEMPLATE app`;
  - `/query`: the row count, `now()`, and Postgres's start time;
  - `/reset`: recreates `app` from `app_template`.
- **Templates:**
  - `pg-golden` seeds at start, so its golden snapshot holds a seeded, running server.
  - `pg-plain` starts Postgres empty.
- **Timing:** `run.sh` times each step through the router bridge. Times include the `kubectl ate` call and the router, not just the resume.

## Results

Golden snapshots for both templates were ready **11 s** after the templates were created, including initdb and the 200,000-row seed.

| Path | Step | Time |
|---|---|---|
| Golden | create a workspace from the template, then first query (200,000 rows present) | 0.72–1.15 s |
| Warm tag | first wake of a plain sandbox | 0.35 s |
| | seed 200,000 rows with an index | 1.11 s |
| | suspend synchronously | 1.42 s |
| | tag the snapshot | 0.54 s |
| | fork a workspace from the tag, then first query (200,000 rows present) | 0.76–1.14 s |
| | reset the database from `app_template` | 0.41 s |
| | wake the fork again after a suspend | 0.53 s |

Every workspace reported the same `pg_postmaster_start_time`, the moment the template's golden sandbox started Postgres. Workspaces resume a running Postgres; they never start one or replay WAL.

## What this means
- **Warm, seeded services work, and they're fast.** A workspace forked from a tag answers a query about a second after it's created, with its data and server process already in place. We give up nothing by seeding once and forking many times.
- **The warm stage can run in a live sandbox.** Seeding, snapshotting and tagging took about 3 s for this data set. This is the path for steps that need the network or our egress rules, which a golden boot doesn't have.
- **Template databases make resets cheap.** Agents can return to the seeded state in under half a second without a new sandbox.
- **Substrate drops Linux capabilities by default.** `initdb` and switching to the `postgres` user need `CHOWN`, `SETUID`, `SETGID`, `DAC_OVERRIDE` and `FOWNER`. Environment specs need a way to declare them.
- **Fork syntax.** A fork from a tag names its template too (`--template … --tag …`). The tag only works with the template it came from (see the Substrate notes in [0005](0005-buildkit-environment-builds.md) and `reference/substrate.md`).
- **Dev worker capacity is tight.** Each 2-CPU sandbox fills a dev worker, so the dev pool holds two running sandboxes at once.

## Still to measure
- Larger data sets (1, 5 and 10 GB) and a cross-node resume, where the snapshot downloads first (about 0.55 GB/s in [0003](0003-resume-vs-size.md)).
- Postgres after a long suspension: clock jumps, autovacuum, statement timeouts.
- A real app server and a dev server warmed alongside Postgres.
- Several services in separate containers of one template, compared with one container.
