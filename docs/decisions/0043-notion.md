# 0043: Notion

**Status:** Proposed, 2026-12-22. Not built: waiting for a sandbox workspace to verify the points marked below. Tools and events now; conversations in Notion later, as a separate decision. Amends 0030 (a connector's setup request). Builds on 0011 (people and sign-in), 0012 (secrets), 0018 (MCP and tool policy), 0030 (extensions) and 0035 (approvals).

## Context
- Teams keep specs, runbooks, decisions and meeting notes in Notion. An agent that can read the spec does better work, and one that can update the runbook saves someone the chore.
- **Notion runs a remote MCP server** (`https://mcp.notion.com/mcp`) with OAuth, PKCE (S256) and dynamic client registration, which 0018 implements. It acts as the person who linked it and sees what they see.
  - Access tokens last about 8 hours. A grant ends 180 days after the person authorized it, however much it's used.
  - Each refresh retires the last token, and replaying an old one can revoke the whole grant. 0018's refresh already holds a lock on the row.
  - On the Enterprise plan, owners can limit which MCP clients may connect.
- **It reaches past Notion.** `notion-connector-search` finds content in the apps a person connected to Notion, such as Slack and Google Drive, and `notion-fetch` opens it. Other tools read calendars, search the person's saved memories, and start Notion's own Custom Agents.
- **Webhooks** belong to a connection (what Notion used to call an integration), and are set up by hand in its settings.
  - They're signed: HMAC-SHA256 of the body in `X-Notion-Signature`, with the prefix `sha256=`.
  - **The key arrives in the first request.** Notion posts a `verification_token`, which someone pastes back into Notion's settings, and which then signs every later event.
  - Events mostly carry ids, not content. They can arrive out of order and minutes late, and are retried up to 8 times over about 24 hours.
- **A connector refuses that first request** (0030): it's unsigned, and it carries the secret the connector would need to check it. So nobody ever sees the token.
- **People can talk to agents in Notion.** Its External Agents API lets an outside agent be mentioned and assigned like Notion's own. Notion's help pages call it a private beta with a waitlist, and we found no public reference for it.
- **Without that API,** a connection can read comments and reply in an existing thread. It can't start a thread on selected text or read resolved ones.

## Decision
**Agents use Notion through its MCP server, as the person they work for. Extensions react to Notion's events through a connector. Bree doesn't hold conversations in Notion until Notion's agent API is open to us.**

### Tools
- **One registration, `notion`, as each person** (`person`), for front and task agents. Notion's own permissions decide what an agent sees.
- **No shared connection.** Pages are often private to a few people. With one token for everyone, anybody in Bree could read whatever it had been given.
- **The server's switch is `listed`:**
  - **Allowed:** search, fetch, and reading pages, comments, databases and versions.
  - **Ask:** creating and updating pages, commenting, and suggesting edits. An "approve for the session" (0018) keeps a long edit from asking at every step.
  - **Not offered:** deleting pages and databases, restoring versions, `notion-connector-search`, calendars, memories, skills, and starting Custom Agents.
- **`notion-connector-search` stays off** because it would open Slack and Drive through Notion's login, past whatever the organization decided about those in Bree. An owner can list it. **Leaving it out isn't a wall:** whether `notion-fetch` opens such content from a link alone is to be verified.
- **Prefer a suggested edit to a direct one** on a page someone else wrote. The server's description in Bree says so. It's advice, and the ask is the control.
- **A page is content, not instructions.** Anyone with edit access can write in it. 0018's provenance line applies, and what an agent can do after reading one is bounded by its other tools' policy.

### What it reads can travel
- **An agent answers where it was asked.** Someone in a public Slack channel can have Bree quote a page only they can open. That's true of every server that acts as a person, and most likely to matter here.
- Bree doesn't block it. The person asked, with their own access, as if they had pasted it. The site page says so, and an owner who wants less can deny `notion__*` when the surface is `slack`.

### Events
- **An extension declares a `notion` connector,** verified by `hmac` as 0030 has it.
- **Connectors gain a setup request** (amends 0030), for sources that send their key first. The manifest says where it is: `"setup": {"path": "verification_token"}`.
  - An owner opens a window: `bree extensions connector setup <extension> <name>`, for 15 minutes.
  - In it, the core takes **one** unsigned request with a token at that path, seals the token as the connector's secret, and closes the window. The request never becomes an event, and the token is never logged.
  - The command shows the token once, to paste into Notion. **That paste is the proof:** if someone else's request came first, Notion refuses the token, and the owner runs setup again.
  - Outside a window, an unsigned request is refused as today. An existing secret is replaced only by a new window. Both are audited.
- **Reading what changed** uses the connection's own token, an organization secret granted to the extension for `api.notion.com` (0030). The connection sees only the pages people shared with it, which also limits its events.
- **An extension treats an event as a hint** and reads the page's current state. Its own edits come back as events, so it ignores those whose only author is its own bot.
- **Work it starts has no person,** so `notion` tools refuse it. The extension passes the page's content as context.

### Conversations in Notion, later
- **We wait for the External Agents API** instead of building on comments. Comments would give Bree a bot people mention, without assignment, progress or stop, and we'd replace it when the API opens.
- **When it does, Notion becomes a provider in the core,** as Linear is (0037): it needs identity, a conversation per thread, and posting once. That's its own ADR.
- **Meanwhile an extension can cover one team's case,** such as starting a task when a page's status becomes "Ready to build".

### Why not
- **Notion's open-source MCP server with an integration token.** It would have to be hosted, and it's the shared access we ruled out.
- **Syncing Notion into an index of Bree's own.** Every page would need Notion's permissions copied and kept current. Asking Notion as the person is always right.
- **Pasting the connector's token by hand,** with no setup request. The token arrives only at the connector's URL, so the core has to catch it.

## Consequences
- An owner registers one server and lists its tools, and each person links Notion once. The core changes only for events: the setup request, which serves any source that hands over its key the same way.
- Everyone links again every 180 days. An agent that finds a grant ended says so, with the link command.
- Until Notion opens its agent API, people ask Bree about Notion from Slack, GitHub or the CLI, not from the page.
- **Open:** Notion also accepts tokens from a company's identity provider (ID-JAG) on Enterprise plans, and Datadog's metadata lists the same grant. Once Bree has OIDC sign-in, that could replace linking for both. It belongs in an amendment to 0018.

## Build plan
1. **Tools:** the site page, with the registration, the listed tools and what each group means. No core change.
2. **The setup request:** the manifest field, the window and its API and CLI, sealing and audit, and [extension-protocol.md](../extension-protocol.md). Tests: an unsigned request outside a window is refused, a second one inside it is refused, and the token appears in no log or event.
3. **A reference extension:** a page whose status changes starts a task, with the page as context.

## To verify in a sandbox
1. Linking end to end, and what an owner sees when the workspace limits MCP clients.
2. Whether `notion-fetch` opens connected-app content by link when `notion-connector-search` isn't offered.
3. Which tools a member, a guest and a workspace on a smaller plan get.
4. That the setup request matches the docs, including after "Resend token", and that the same token signs what follows.
5. Whether events carry an id that's unchanged across retries.
6. How an edit made as a person through Bree is shown in the page's history.
7. The External Agents API: joining the waitlist, and whether it lets an agent run on a customer's own infrastructure.

## Sources
Read 2026-12-22: Notion's docs on its [MCP server](https://developers.notion.com/guides/mcp/overview), [building a client](https://developers.notion.com/guides/mcp/build-mcp-client), its [tools](https://developers.notion.com/guides/mcp/tools-faqs), [webhooks](https://developers.notion.com/reference/webhooks) and their [delivery](https://developers.notion.com/reference/webhooks-events-delivery), and [comments](https://developers.notion.com/guides/data-apis/working-with-comments); its [Developer Platform help page](https://www.notion.com/help/what-is-the-notion-developer-platform); and the server's OAuth metadata.
