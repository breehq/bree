# 0039: Connected apps bring their own people

**Status:** Proposed, 2026-12-16. Amends 0011 (a new kind of sign-in, and people who aren't members) and 0018 (tools that ask by default). Builds on 0003 (credentials never in the sandbox), 0008 (front agents), 0009 (organizations are tenants), 0012 (secrets) and 0035 (approvals). Goes with 0040 (agent profiles, proposed).

## Context
- A company wants Bree inside its own product: a panel on a record's page where the signed-in person asks questions, and where Bree may have posted first. The app has already authenticated that person and knows what they may see.
- Bree can't take the app's word for it today. The API accepts only sessions from Bree's own sign-in (0011), and an MCP server that acts as each person needs each of them to link it in a browser (0018). People would sign in twice to use one page.
- OIDC sign-in, when it ships, says who someone is. It doesn't say which record they're looking at or which tools belong on that page. The app knows both.
- Conversations are open to the organization: any member can list and read them. That's wrong for an app whose records have their own permissions.
- Some work starts before anyone is there, such as a first review when a record is created. The people who open the record later should find it in the same conversation.

## Decision
**An organization connects an app. The app vouches for a person, on one resource, with a set of tools, for a few minutes at a time. The app can also start work as itself, before anyone is there, with tools an owner lists for that alone. Without one or the other, the agent in an app's conversation can do nothing.**

### Connecting an app
- **An owner registers it** (`bree apps add`, `POST /apps`): a name, its public keys (a JWKS URL or the keys themselves), the registered MCP server its tools come from, the tools its conversations may use, which of those run without asking, the tools it may use with nobody present (none by default), and the profiles its agents use (0040). Changes are audited.
- **Bree holds no secret of the app's.** The app signs; Bree verifies.
- **Registering the app stands in for 0011's invitation,** which names one person by verified email. The owner lets in the people this app vouches for, and only into this app's conversations.

### An app with tenants of its own
- **Each of the app's tenants is a Bree organization.** Organizations already separate data, policy, secrets, audit and sandboxes (0009, 0012), so one tenant's conversations can't reach another's. A tenant field inside one organization would rest on every query remembering it.
- **An instance admin connects an app that serves several organizations;** each organization's owner turns it on and lists its tools. The registration belongs to the instance and holds no tenant's data; what an organization turned on is its own. Tenants can differ in what their agents may do.
- **The assertion names the organization,** and the exchange is refused unless the app is on there. The same person in two tenants is one user with a principal in each, and the tenants share nothing else.
- **Who gets access is the app's decision.** Requests, approvals, plans and roles stay in the app. A person or tenant it hasn't let in never gets an assertion.

### Vouching for a person
- **The app's backend exchanges an assertion for an access token** (`POST /apps/token`, RFC 8693). The assertion is a JWT the app signs, good for one use and at most 5 minutes. It carries:
  - the app, Bree as its audience, and the organization;
  - `sub`: the app's own stable id for the person, with a display name and, if the app has verified it, their email;
  - `resource`: the record and the audience, which together name the conversation;
  - the profile a new conversation starts with, from those registered;
  - a **delegated credential**: an access token for the app's MCP server, issued by the app for this person, this resource and these tools.
- **Bree's access token** lasts 15 minutes at most, and never longer than the delegated credential. It has no refresh token: the app vouches again while the person is there. It opens one conversation, and it can read, send and decide that person's approvals there. Nothing else in the API accepts it.
- **It stays on the app's backend,** which relays messages and events. A browser never holds it. So Bree trusts the app to send only what the person said and decided, as it already trusts the app to say who they are. The audit trail records that a message or a decision came through the app.

### Who the person is to Bree
- **The same person as everywhere else.** The app is one more sign-in identity (0011), beside GitHub and OIDC: the provider is `app:<name>`, the subject is the app's id for them. Someone who uses Bree in Slack, the CLI and the app is one user, and the audit trail shows one person.
- **Linking takes one step, once.** The app's page offers it: they sign in to Bree the way they already do, and the app's identity joins that user. Until then, or if they have no other sign-in, the app's identity has a user of its own, and linking later merges the two.
- **An instance admin may let an app link by email,** for domains the company owns and emails the app has verified. Then nobody links by hand. It's off by default: an app that could claim any email could become anyone, which is why Slack linking never matches by email (0024). It takes an instance admin because users belong to the whole install.
- **Someone who isn't a member of the organization can still use the app's conversations there.** Their principal has a user and no role. This amends 0011, where every human principal is an owner or a member. Having no role opens nothing else, and whatever looks up or lists members has to leave them out. If they're invited later, the same principal gets a role.
- **How they came in limits what they can do.** The app's token opens the app's conversation and nothing more, even for an owner, and being an owner in Bree adds nothing to what they may do in the app.

### Acting as the person
- **Tool calls use the delegated credential** of the person the agent acts for: the sender of the latest message it took in. This is a new way for the core to authenticate to an MCP server, `app`, beside `none`, `secret` and `person`. The core seals the credential, sends it only to that app's server, and deletes it when it expires.
- **When it has expired, the call is refused,** and the agent is told the person has to come back. There is no fallback to another person, the app or Bree.
- **What a call may do is an intersection:** what the person may do in the app, what the delegated credential covers, the tools the app was registered with, and the organization's tool policy. The policy's `surface` gains `app:<name>`.
- **Bree's own tools aren't offered** in an app's conversations, beyond `bree_help` and `whoami`: no repositories, tasks, Slack or network requests.
- **Tools ask unless the owner listed them as running without asking.** This amends 0018, where a registered server's tools all run until the tool policy restricts them. The list is the owner's, not the server's own read-only marking, which is an untrusted description like the rest of what it says about itself. The app shows the approval in its own page, through the approvals API (0035).

### Working before anyone is there
- **The app opens the conversation as itself,** once an owner has listed the tools for it: an assertion with no person, and a delegated credential for an identity of the app's own. The agent can use only those tools until a person arrives. Its list shows the others too, since a harness may read the list once per session; calling one is refused.
- **Nothing asks, because nobody is there to answer.** The listed tools run; one the tool policy would ask about is refused, rather than sent to an owner who may not see the conversation.
- **It acts for the app's principal** (a new kind, `app`, beside `human`, `bree` and `extension`), not Bree's. The app started the work and its permissions bound it, so the audit trail should name it; Bree's own principal has no identity in the app to act with.
- **What it writes is the conversation's first message.** When a person arrives, the agent acts for them, and the app's credential is no longer used for that conversation unless the app sends again.

### Who can read the conversation
- **An app's conversation has the app's audience.** Only people the app vouches for on that resource can read it. Members can't, and owners see that it exists, who acted and which tools ran, not its text. The activity feed follows the same rule, and so do approvals: an owner sees that one was asked for and decided, not the call's arguments or the output around it, which owners can read today.
- **One record can have several conversations, one per audience,** such as a company's staff and its customer. Nothing said or read in one reaches the other.
- **The app scopes the delegated credential to what that audience may see,** not to everything the person may see. What the agent reads for one person stays in the conversation, and the next person can ask about it. Bree can't check this, since only the app knows its permissions, so it's part of the contract.

### Ending it
- Disabling an app refuses new exchanges, ends its access tokens and deletes its delegated credentials at once. A person the app stops vouching for is out within 15 minutes.

### Why not
- **OIDC sign-in inside the app.** Still wanted for Slack, the CLI and the web. Here it means a second sign-in, and it can't carry the resource or its tools.
- **A service credential plus a header naming the person.** One leaked secret could act as anyone, and the app's server would have to trust Bree's claim about who is asking.
- **Bree asks the app for a credential when it needs one.** The agent could then keep acting for someone who left. With a delegated credential, its authority ends when the person's does.

## Consequences
- A company can put Bree in its product without a second sign-in, and its own permissions stay the ones that count.
- An agent in an app has no standing authority: it acts on credentials the app issued minutes ago, for a person or, where an owner allowed it, for the app. A long answer can outlive a credential; the app renews while the page is open.
- The app has work to do: sign assertions, issue narrow short-lived credentials, relay events, and render the chat and approvals.
- Conversations gain an audience. Today's conversations keep the one they have; private Slack threads can use the same mechanism later (0024's deferred audience checks).
- **Depends on:** front agents that aren't about code. Their instructions are fixed and assume repositories and tasks. 0040 (agent profiles) gives an app its own.
- **Open:**
  - Whether owners may read an app's conversations for support, with the read audited.
  - How an app deletes a conversation when its record is deleted, and who sets retention.
  - Creating a tenant's organization through the API, with who owns it and whose model key it uses.
  - Limits per app: conversations, concurrent agents and model spend.
