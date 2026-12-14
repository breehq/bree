# 0033: Network access for agents' sandboxes

**Status:** Proposed, 2026-12-14. Builds on 0003 (credentials never in the sandbox), 0006 (Substrate's egress gateway), 0019 (environments come from the repository) and 0025 (secrets with egress grants). Leaves build steps' egress (0023) as it is.

## Context
- **Agents reached almost nothing.** An agent's egress policy allowed the model API, Bree's tool gateway, the git gateway, and the hosts of secrets granted to agents. The only way to let an agent reach a host was to grant it a secret for that host, so a task couldn't `npm install`, read a public API's documentation, or fetch from a mirror that needs no credential.
- **Teams need different things in different places.** A task agent in a Node repository needs npm; one in a billing service needs a payment provider's sandbox API; a front agent answers questions and needs neither. What's reasonable is the organization's call, and what a repository needs is known to the people who maintain it.
- **Whoever writes the definition runs the agent.** Definitions change on branches and in agents' own workspaces (0022). A repository that could allow any host would let an agent that edits it open the network to itself.
- **Agents hit closed hosts mid-task.** Today the only recourse is to stop and tell a person, who has no way to open one host for one task.
- **Substrate's egress policy** allows `http`, `https` (intercepted, with effects such as replacing a header) and `tls_passthrough` rules by host name (an exact name, a leftmost `*.` wildcard over exactly one label, or `*`) and port. The most specific match decides; two rules on the same pattern and port are refused at admission. There's no raw TCP beyond TLS, and no UDP. A change reaches a running sandbox within about five seconds, and DNS for a name no rule allows answers `NXDOMAIN`, which nothing logs.
- **The egress gateway reaches whatever its network can.** It resolves a name and dials it. A rule for a name inside the cluster, or `*`, reaches the cluster's services over HTTP and TLS.

## Decision

### Where access comes from, in order of precedence
An agent's egress policy is composed by the core, from five sources:

1. **Bree's own destinations:** the model API with the organization's credential, the tool gateway and the git gateway, with the sandbox's token.
2. **Secrets granted to agents,** each at its hosts with its credential (0025).
3. **The organization's baseline rules** for the agent's kind and repository.
4. **The environment's requests,** each within the organization's ceiling.
5. **Access a person approved for the agent's task.**

A host pattern and port is written by the first source that names it; a later source naming it again is shadowed, and the effective policy says by what. So Substrate never sees a tie, a secret's credential always applies at its host, and a repository can't change how the organization allows a host. Different patterns never conflict: `api.example.com` beside `*.example.com` or `*` is decided by the gateway's most specific match, which keeps Bree's own exact rules in force under an open rule.

**No mixing.** The organization owns the baseline, the ceiling and approvals; the repository owns its requests, within the ceiling. Nothing can be defined in both places: the ceiling only bounds what a repository may ask for, and the baseline wins wherever both name a host and port.

### Rules
- **A rule** has hosts (names, one-label wildcards, or `*`), ports (443 by default, 80 for `http`) and a mode:
  - `inspect` (the default): HTTPS the gateway intercepts and checks per request;
  - `passthrough`: TLS forwarded by its server name without decryption, for clients that pin certificates, carry their own trust store, or tunnel other protocols inside TLS;
  - `http`: cleartext HTTP.
- **Names under suffixes that resolve inside a cluster or a private network are refused** (`localhost`, `local`, `internal`, `svc`, `arpa`, `lan`, `home`, `corp`, `intranet`), and so are IP addresses and single-label names. Bree's own hosts can't be named by any rule.
- **`*` opens every host,** the cluster's internal names included. It's accepted only with an explicit `open` flag, in rules and ceilings alike; the CLI warns on stderr and the activity feed flags it.

### The baseline
- **Owners keep a list of baseline rules,** each for agent kinds (`front`, `task`, `run`; extension workers reach only the core) and repositories (all by default). A rule limited to repositories never reaches a front agent, which works in none.
- **Presets Bree maintains** are named, not copied, so an organization gets Bree's changes with the next release. `package-registries` is the first: npm (and Yarn's mirror of it), PyPI, RubyGems, crates.io, the Go module proxy and checksum database, and Maven Central, in `passthrough` on 443. Public reads need no interception, and passthrough works for clients with their own trust stores.
- **Every organization starts with `package-registries` for task and run agents.** Front agents answer and delegate; they don't install packages, so they don't get it unless an owner adds it.

### Environments request hosts
- **A definition's optional `network` section** lists rules for the environment's agents: `network: {allow: [{hosts, ports, mode}]}`. The builder checks its syntax and reports it with each validation and build; the core never parses a definition.
- **The ceiling bounds what definitions may request:** host patterns, empty by default, so a repository widens nothing until an owner allows it. A request is within it when a ceiling pattern covers each host as the gateway would match: `*` covers everything, a pattern covers itself, `*.example.com` covers `api.example.com` but not `example.com` or `a.b.example.com`. Ports and mode are the repository's choice within allowed hosts.
- **A request outside the ceiling is never silently ignored:**
  - `bree environments validate` (and an agent's `validate_environment`) reports it, naming the host, its path and the command an owner would run;
  - a build whose definition asks for it fails, with the same message;
  - a task's sandbox isn't set up from a build whose request the ceiling no longer covers (`network_refused`);
  - a narrower ceiling takes the host out of running sandboxes at once, and the activity feed says which.
- **A request must fit the ceiling even when the baseline allows the host.** It keeps the rule simple to state and check: what a repository may ask for doesn't depend on what the organization happens to allow today.
- Requests apply to the environment's agents only: not to build steps (whose egress the install sets, 0023) or the warm stage.

### Agents ask a person
- **Off unless an owner enables it,** for chosen agent kinds (task agents by default) and optionally some repositories. Then those agents get the tool `request_network_access`: hosts, optional ports and mode, and a reason.
- **The request goes to the owners,** as a Slack DM with Approve and Decline where they've linked Slack, and through the API and `bree network requests`. It shows the exact hosts, the agent's reason, the task and repository, the person the agent acts for, and the agent's recent activity as the core recorded it, not only the agent's summary. Agents' words are escaped, so they can't become links or mentions.
- **Owners may set a member ceiling.** A request whose hosts all fit it may also be approved by the person the agent acts for, and they get the DM too. `*` and wildcards over a single label (`*.com`) always need an owner. A click counts as the Slack user who clicked, mapped to their principal under the same rules as the API; agents can't decide.
- **Scope: this task, or the organization's baseline.**
  - *This task* (the default): a grant to the agent for as long as its task is open, across freezes, resumes and moves into new builds, ending when the task is cancelled. For a front or run agent, its own lifetime.
  - *The baseline* (owners only): a new baseline rule for that kind of agent in that repository, which the owner can edit or remove like any other.

  We didn't add "this repository's tasks" as a third list. It would be a second per-repository mechanism beside the definition's requests, owned by different people with no obvious precedence between them. The baseline is already the organization's per-repository mechanism, and the definition is the repository's. A repository that keeps needing a host should request it in its definition, reviewed in a pull request, within a ceiling an owner widened on purpose.
- **Nothing opens without a person.** A request expires after 30 minutes. A decline or an expiry is a message to the agent; an approval updates its policy live and tells it. A request for a host its policy already allows is answered at once, and asking again for a pending request doesn't make another. Each agent may have 3 requests pending and make 5 an hour.

### Visibility
- **`GET /tasks/:id/network` and `bree network effective <task>`** list each rule of the sandbox's policy with its source and why it applies, what was shadowed and by what, and environment requests the ceiling left out. The agent sees the same through the `network_policy` tool, and its instructions tell it that a name that doesn't resolve is closed, not down.
- **Every change is audited and on the activity feed:** baseline rules added and removed, settings changed (with `*` flagged), requests made, approved, declined and expired, and requests a narrower ceiling took out of a running sandbox. Each is a structured log line with the organization, agent, task and request.
- Everything is exposed through the HTTP API first: `GET|PATCH /network`, `POST|DELETE /network/rules`, `GET /network/requests`, `POST /network/requests/:id/approve|decline`. Members read the policy; owners with the setup scope change it.

### Not now
- **Protocols other than HTTP and TLS.** Substrate supports nothing else beyond TLS passthrough today. Nothing here rules them out: a rule's mode is the place for them when the gateway supports more.
- **Reporting refused names from inside the sandbox.** The runner could notice resolution failures and report them; for now the effective policy and the agent's `network_policy` tool are how people and agents find out (see [deferred.md](../deferred.md)).

## Consequences
- Task agents can install packages from public registries out of the box, and owners decide everything beyond that. A repository asks for what it needs in code, reviewed like code, and can't ask for more than an owner allowed.
- The precedence makes every host and port's rule traceable to one source. The cost is that a repository can't change how a baseline host is reached (its mode or ports): it adds other ports, or asks an owner to change the baseline.
- **Rule 2 holds.** No source puts a credential in the sandbox; only secrets' rules carry credentials, and they win at their hosts.
- **`*` and broad wildcards reach more than they appear to.** The egress gateway resolves names and dials them, so a name that resolves to a private address is reached too. Installs should restrict the gateway's own network with a NetworkPolicy; Bree can't express address ranges in Substrate's policy today.
- A narrower ceiling can stop tasks from starting until their definitions change or an owner widens it again. That's deliberate: a repository's request either fits the organization's rules or fails loudly.
- An approval for a task follows the agent into new builds; the build's own requests are checked again at each move.
- **Open:**
  - Private-address filtering at the egress gateway, independent of names.
  - Approvals in the conversation where the agent's work was asked for, not only in DMs.
  - Expiry and rate limits configurable per organization.
