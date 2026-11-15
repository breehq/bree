# Bree

A multiplayer AI agent that a company owns and its team builds together. She
lives where the team works: Slack, GitHub and Linear first.

This is the **home repo**. It holds the docs and decisions, and it brings the
project repos together.

```bash
git clone https://github.com/benjaminwood/bree && cd bree
bin/bootstrap   # clone every project in config/repos.yml
bin/doctor      # check tools, auth and repos
bin/sync        # fast-forward clean default branches
bin/dev up      # local kind cluster running Agent Substrate
```

- [Vision](docs/vision.md)
- [Architecture](docs/architecture.md)
- [Decisions](docs/decisions/)
- [First goal](docs/first-goal.md)
- [Working in these repos](AGENTS.md)
