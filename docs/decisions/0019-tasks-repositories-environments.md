# 0019: Tasks, repositories and environments

**Status:** Accepted, 2026-11-27. Supersedes 0014 (environments owned by organizations). Amends 0016 (builds' sources) and 0008 (continuing tasks). Amended by 0020 (tasks can be started directly), 0022 (a task agent can move into a new build) and 0032 (tasks expire).

## Context
- Under 0014, an environment was a name an organization owned, pointing at its latest build. Any source could be built into any name. A task's repository came from whatever build its environment pointed at, so the front agent couldn't say which repository it meant, and rebuilding an environment from local files silently took its repository away.
- A task checked out the commit its environment was built from, so stale builds meant stale code.
- People think in repositories, not environments. Work continues: a review on a pull request, a follow-up on a branch. Starting a new task loses the session that already holds the context.
- Teams share branches. Several people, and several tasks, may push to one.
- Builds from local files exist only to develop Bree itself.

## Decision

### Every task works in one repository
- **`start_task` names a repository**, one of the organization's. A task has exactly one; there are no tasks without a repository and no tasks across several. Questions that need no repository are the front agent's to answer, and cross-repository work is several tasks.
- **It starts from a base:** the default branch, a branch, or a pull request's branch (from the same repository; forks aren't supported). The core resolves it to a commit when the task starts, and the workspace is a clone at that commit.
- **The person must be able to read the repository,** checked at the provider with their linked account before anything starts. A person without a linked account can't start tasks there.

### Environments come from the repository
- **An environment is a file in the repository's `.bree/environments/`,** named after the file (0016). The organization doesn't own or name environments.
- At start, the core asks which environments the commit defines:
  - none: the generic environment, the organization's runtime (0012);
  - one: that one;
  - several: the task names one.
- **A build is an environment of a repository at a commit.** A task reuses a build of the same tree that hasn't failed, or starts one; steps and the warm stage are cached by content, so an unchanged environment rebuilds in seconds and reuses its warm snapshot. There's no "current build" pointer.
- **The image owns the toolchain and services, git owns the code.** The workspace clones the repository at the task's commit over the environment's build.
- **Builds come only from commits** the builder fetches. Uploads of local files are gone from the API, CLI and builder. Owners can build ahead of time: `bree git repos build`.

### Continuing tasks
- **A task records its branch and pull request:** from its base, from the branches its pushes update (reported by the git gateway), and from `open_pull_request`.
- **The front agent continues a task rather than starting over,** because its agent's session holds the context. `message_task` continues any task the person can see, running or suspended; a suspended agent resumes with its session. The turn's outcome goes to the conversation that sent the message.
- **`list_tasks`** lists the tasks the person can see: those of the conversation, and those in repositories they can read. Each says where it works (repository, environment, branch, pull request), who asked, whether it's from this conversation, when it was last active and its latest result.
- **`start_task` doesn't start a task while open tasks could continue the work:** it returns them. They are the open (not cancelled) tasks the person can see that work on the branch, and, from a conversation, the open tasks that conversation started in the repository, whatever their base. A task started from the default branch has no branch, so without the second rule a follow-up in the same conversation would always start over. Started directly (API, CLI), with no conversation, only the branch's tasks are returned.
- **Continuing or starting new is the front agent's judgment,** made with the candidates in hand: `message_task` when the request carries on a task's work (the same change, a follow-up, work that builds on what it found or changed), `start_task` again with `new: true` when it's separate work. The core lists the candidates in code; the tool descriptions say how to choose. This is advice, not a lock: branches are shared, and nothing gives a task a branch of its own.
- Concurrent pushes are git's business: a rejected push is fetched, rebased and pushed again.

## Consequences
- `bin/dev smoke` runs against a connected repository (`breehq/demo` in dev) instead of uploading `dev/demo-app`.
- The front agent gains `list_repositories` and `list_tasks`; `list_environments` is gone.
- Tasks in a repository with several environments need the front agent to pick one; it learns the names from the refusal.
- **Open:**
  - A suspended task whose snapshot is gone can be re-created from its branch, but its session would be lost. Only pushed work survives that.
  - Seeing a task from another conversation shows its title and latest result to someone who wasn't there. Whether that needs more than repository access is a question for information-flow labels.
  - Building on push, so a task rarely waits for a build (deferred, 0017).
