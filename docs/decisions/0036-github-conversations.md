# 0036: Conversations on GitHub

**Status:** Accepted, 2026-12-15. Builds on 0008 (front agents and task agents), 0017 (git providers), 0019 (tasks, repositories and environments), 0020 (the ACP bridge), 0024 (Slack), 0028 (coordinator ownership) and 0035 (approvals).

## Context
- Much of a team's work about code happens in issues and pull requests. 0017 left "Bree mentioned in issues and pull requests" for later.
- Bree's GitHub App already receives `issue_comment`, `issues`, `pull_request`, `pull_request_review` and `pull_request_review_comment` deliveries for connected repositories, and records them as events for extensions (0030).
- **GitHub isn't Slack:**
  - Anyone can comment on a public repository. In Slack, everyone who talks in a team's workspace is someone the team let in.
  - Comments aren't chat. There's no streaming, no message only one person sees, no direct message and no thread status. Every new comment notifies everyone watching.
  - A comment can quote earlier comments, so a mention can reach Bree again as quoted text.
- **Bree acts as the person who asks** (0017), and an agent's authority comes only from the message it acts on (0020).
- 0035 left a page per Bree session open, for surfaces that can't carry an approval prompt.

## Decision

### Mentions
- **A mention is `@<app slug>` as a word**, matched case-insensitively. It doesn't count inside quoted lines (`>`), code blocks or inline code.
- **What can carry one:**
  - a new comment on an issue or pull request (`issue_comment`);
  - a review comment on a pull request's diff (`pull_request_review_comment`);
  - a submitted review's body (`pull_request_review`);
  - a new issue's or pull request's body (`issues` and `pull_request`, `opened`).
- **An edit counts only when it adds a mention** the earlier text didn't have. Other edits change nothing.
- **Only a connected repository's events count:** a repository an owner added through the connection the delivery came through (0017). Everything else is ignored before anything is written, as today.
- **Apps never start anything.** A comment whose author is a bot, Bree's own included, isn't a mention. It can still appear as context.

### Who Bree acts for
- **The author of the mention is the principal:**
  - their GitHub account must be linked to a Bree person (provider `github`, by account id, 0011);
  - that person must be a member of the repository's organization;
  - they must have write access to the repository, as GitHub says when the mention is handled. Bree asks GitHub with its installation token each time.
- **Someone without write access gets a 😕 reaction and nothing else.** On a public repository anyone can mention Bree, and a reply would let strangers make it post. Their mention reaches no agent.
- **A collaborator Bree can't act for** gets one comment per issue or pull request explaining what to do:
  - if their account isn't linked, link it (`bree auth link github`, or sign in to Bree with GitHub);
  - if they're linked but not a member, ask an owner of the organization for an invitation.
- **Each mention is checked when it's handled.** Write access, a link and membership found earlier count for nothing.

### An issue or a pull request is a conversation
- **The first mention starts the conversation** (`github_threads`): its organization, connection, repository, number, whether it's an issue or a pull request, and its conversation. It's titled from the issue's or pull request's title.
- **Bree tells the front agent where it is**, at the top of each message:
  - the repository, the number and title, and whether it's an issue or a pull request;
  - for a pull request, its head branch, its base branch and its state.

  The front agent works on a pull request's branch by passing `pull_request` to `start_task`, which resumes the pull request's open task if there is one (0019).
- **Each mention catches up.** The thread keeps the latest comment Bree took in. A mention brings, as background before the mention itself:
  - on the first mention, the issue's or pull request's body;
  - every comment, review and review comment since the last one Bree took in, oldest first, leaving out Bree's own;
  - for a review comment, its file, line and diff hunk;
  - at most the latest 200 items and 40,000 characters, saying how many were left out.
- **Each item names its author and whether they're a member of the organization.** Text from people outside it, and from apps, is marked as such, so the agent can weigh it. Labels that follow content between conversations are deferred.
- **Authority comes only from the mention's author** (0020). Catch-up context gives none.

### Taking mentions in
- **The webhook path stays the same:** verify, take the delivery once, record what it asks for and answer.
- **A mention is recorded once** (`github_mentions`), keyed by the connection and the comment, review or issue it's in. It holds GitHub's payload until it's handled, then only what it became.
- **A job per thread takes in the thread's mentions in order.**
  - It holds the thread's claim (0028) while it works, so one node at a time writes to a thread. A job that finds the claim taken tries again shortly.
  - A mention that fails is tried 3 times, then marked failed. The thread is told, with a comment saying the mention couldn't be taken in.
- **Unlike Slack, a GitHub thread keeps no process.** Nothing streams, so jobs and the database hold everything.

### Posting
- **Bree posts as its app**, with an installation token narrowed to the repository and to the issue and pull request permissions. The work a person asks for still runs as them: pushes and pull requests use their token (0017).
- **The front agent writes plain Markdown.**
  - Team mentions (`@org/team`) and mentions of Bree itself are neutralized, so a reply can't ping a team or mention Bree.
- **A mention gets a 👀 reaction when it's taken in.** The reaction comes off once its comment is posted. A mention that fails gets a 😕 reaction, and its comment says why, in the words 0024 uses for owners' fixes (`bree orgs retry`, `bree secrets set …`).
- **Each mention gets one comment from Bree, edited through its life** (`github_posts`, claimed and abandoned as `slack_posts` are). It's created when the front agent's run for the mention ends. A mention in a review comment is answered in that review thread; anything else is answered on the issue or pull request. A new mention gets a new comment.
- **The comment shows the front agent's latest reply to the mention, then a status block for each task the mention started or continued,** edited at most once every few seconds. Each block shows:
  - the task's status, its branch and its pull request;
  - what the task waits for: its build, its workspace, or a person's approval;
  - how to follow it (`bree tasks show <task>`);
  - a link to the conversation's page.
- **A task's outcome, relayed back to the front agent, replaces the reply above its block.** A run belongs to the mention whose message it took in; a run that took in only relayed outcomes belongs to the mention whose comment shows those tasks.
- **A task continued from a later mention moves to that mention's comment.** The earlier comment keeps one line pointing to the later one.
- **GitHub doesn't notify anyone of an edit.** When a task's outcome replaces a reply more than two minutes old, Bree also posts a short comment that mentions the person who asked, says how the task ended, and links to the edited comment.
- **Text past GitHub's limit of 65,536 characters is cut from the reply**, closing an open code block, with a note. Status blocks stay whole.

### A page per conversation
- **`/conversations/<id>` on the core's web server** shows a conversation:
  - its tasks and their status;
  - its pending approvals and its tasks' pending approvals (0035).
- **Only members of the conversation's organization who are signed in see it.**
  - For a conversation on GitHub, they must also be able to read its repository, checked with their linked account, as tasks are.
  - Each person sees Approve and Decline only on the approvals they may decide, under 0035's rules.
  - Stop and Cancel appear on tasks they may stop.
  - Every decision goes through the same functions as the API and the CLI.
- **Approvals aren't posted in the issue or pull request.** A tool call's details can be private, and the repository may be public.
  - A task waiting on an approval says so in its status comment, with the page's link.
  - People who linked Slack still get the direct message, and `bree approvals` works as before.

### Losing access
- **An app uninstalled** (`installation.deleted`) marks its connection and its repositories `removed`. Suspended and unsuspended installations mark the connection `suspended` and `active`.
- **A repository taken out of an installation** (`installation_repositories.removed`) is marked `removed`. Repositories added to an installation aren't added to Bree: owners add them (`bree git repos add`).
- **Nothing starts on a repository that isn't active:** no tasks, builds or conversations. Each refusal names the cause and the fix, and `bree git connections` and `bree git repos` show the status.

## Consequences
- A team can ask Bree for work where the work is discussed: on the issue, or on the pull request it should change. Only people who can push to the repository can ask, and Bree acts as them.
- People outside the team can't make Bree act or post, even on a public repository.
- People see one comment per request, which changes as the work moves, and one more when long work ends.
- Approvals have a page that every surface can link to. Linear can use it too.
- **Not built yet:**
  - Assigning an issue to Bree, labels and review requests as triggers.
  - Removing a deleted comment's text from the conversation.
  - Working on pull requests from forks (0019): a conversation can start on one, but a task can't.
  - Labels that track where content came from, so text from outside the organization can't move into a private conversation.
