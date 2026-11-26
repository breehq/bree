# Bree: Vision

> Bree is the town where every road meets, and everyone ends up in the same common room.

## The problem

Teams are doing serious work with AI, but they're doing it alone. Each person
builds their own prompts, skills, scripts and agent setups. These live on one
laptop and help one person. When that person learns how to get an agent to
ship a migration safely, triage an incident or review a PR the way the team
likes, nobody else benefits.

The work itself is shared. It happens in channels, issues and pull requests,
where the whole team can see it. The AI is the only part that stays private.

## What Bree is

Bree is an AI agent that **the company owns and the team builds together**.

- **Multiplayer by default.** Bree lives where the team already talks and
  works together, starting with Slack, GitHub and Linear. She is one agent with
  shared context, not a private 1:1 assistant per person.
- **Compounding.** When someone teaches Bree a skill, adds a tool or tightens a
  policy, the whole team gets it.
- **Owned and governed by the company.** The company decides what Bree may do
  on her own, what needs a human's approval and what she may never do.

## Who it's for

Teams that are doing serious work with AI. Software teams come first, and the
first features focus on **software factory workflows**: turning intent into
issues, issues into pull requests, pull requests into reviewed and shipped
changes, and keeping all of it visible to the team. Other kinds of teams come
later, on the same platform.

## Values

These are product commitments, and the architecture enforces them. See
[architecture.md](architecture.md) for how.

### Identity
Bree acts as the person who asked. A comment she posts or a PR she opens on
someone's behalf is attributed to that person and limited to what that person
may do. When nobody asked, because the work is autonomous, Bree acts under her
own identity, with her own limited permissions.

### Intent
Humans define intent: for a one-off task, or for ongoing and autonomous work.
*Intent* is a core word in this product. Bree does what the intent asks, no
less and no more. Intent is a first-class, recorded object, not a stray
sentence in a prompt.

### Access
Bree never holds credentials directly. We're deliberate about every way Bree
touches the outside world. Humans have fine-grained control over what Bree may
do on her own and what needs explicit approval.

### Procedures and rules
Models reason well and follow procedures poorly. So we let them reason, and we
don't rely on them to follow procedures. Wherever possible, rules live in
code, at boundaries the model can't talk its way past.

### Failure
Fail loudly. Fail closed. If Bree can't tell whether she's allowed to do
something, she isn't.

### Self-improvement
Bree gets better on her own. We measure how she performs, on real work and in
evaluations, and we build systems that turn those measurements into
improvements.

### Security
Enterprise grade from day one: isolation, sandboxing, least privilege, a
complete audit trail and no shortcuts.

### Agent-first platform
Everything a human can do in Bree, an agent can do first, through the API and
MCP. That includes registration and setup. People start with the CLI: anything
a web UI could do, the CLI does first. A web UI, if there is one, is one more
client of the platform, not the place where the platform lives.

## What Bree is not

- **Not a personal assistant.** Bree belongs to the team. Individuals can bring
  their own model subscriptions, but the agent, its skills and its memory are
  shared.
- **Not a chatbot bolted onto a coding agent.** Every response comes from a
  capable agent with a shell and a file system, in a sandbox.
- **Not a black box.** Every action is attributed, policy-checked and auditable.

## First surfaces

1. **Slack**: where the team talks to Bree and where Bree reports back.
2. **GitHub**: where the code changes, through pull requests, reviews and checks.
3. **Linear**: where intent becomes tracked work.

Docs, email and other surfaces come later, on the same model: a surface is an
adapter, not a new product.
