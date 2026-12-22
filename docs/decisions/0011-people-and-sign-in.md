# 0011: People, sign-in and onboarding

**Status:** Accepted, 2026-11-26. Amended 2026-12-06: GitHub sign-in goes through the install's GitHub App, which the setup code creates. Amended 2026-12-07: invitations have links, which Bree can send in Slack. Amendment proposed 2026-12-22: people a connected app vouches for ([0039](0039-connected-apps.md)).

## Context
- Bree is for whole teams. PMs, designers and support people talk to it in Slack and Linear, and many of them have no GitHub account.
- Enterprises want their own SSO (Okta, Entra, Google), and self-hosters may not use github.com at all.
- The architecture already gives a person one global identity, with external identities linked to it, and organization memberships (architecture, Identity and multiplayer).
- The CLI is the first interface (ADR 0010). Onboarding has to work from it end to end, with a browser only where a person must consent.

## Decision
**GitHub is the first way to sign in. It is not required, and it is not what a Bree account is.**

**Model:**
- **User.** A person, global to the install, outside every organization. A user is a name and their verified email addresses. A user can't act until they're a member of an organization.
- **Sign-in identity.** A provider plus that provider's user id, linked to one user. GitHub is the first provider, and generic OIDC (covering Google, Okta, Entra and Slack) follows. A user can have several identities. Providers plug in without changing the model.
- **Membership.** A human principal in an organization belongs to exactly one user. It has a role: `owner` or `member`. Bree's own principal has no user. A human principal without a role isn't a member: it's someone a connected app vouched for ([0039](0039-connected-apps.md)), who can use that app's conversations and nothing else.
- **Instance admin.** A user who may create organizations on this install.
- **An organization doesn't need GitHub.** Connecting GitHub, Slack or Linear is a later and separate step (a connection, ADR 0009).

**Providers, in order:**
1. **GitHub:** built.
2. **Generic OIDC:** Google, Okta, Entra and Slack through one provider type. Planned, not yet built.
3. **Email one-time codes:** the fallback for people without an identity provider. The install needs a way to send email. Optional per install.
4. **Passkeys:** maybe later, as a second factor or a primary sign-in that recovers through email.

**No passwords.** Bree never stores passwords. A password table invites brute force, credential stuffing and breach disclosure, and it needs reset, lockout and MFA flows of its own. Companies on SSO would turn passwords off anyway. Email codes reach the same people without a stored secret.

**Signing up is closed by default.** A new person gets a user only when one of these is true:
- they present the install's **setup code**, which makes them an instance admin; or
- one of their verified emails has a pending **invitation**; or
- a connected app an owner turned on vouches for them ([0039](0039-connected-apps.md)). That user can't sign in to Bree, and being invited later gives the same principal its role.

Otherwise, sign-in stops with "you need an invitation". An install can't be joined by anyone who merely has a GitHub account.

**Fresh install:**
1. The server starts with no organizations and logs a one-time setup code. An operator with server access can mint a new one at any time.
2. `bree auth signup --setup-code …` signs the person in and makes them an instance admin. If the install has no GitHub App yet, the sign-in page offers to create it, and the person signs in with it once GitHub hands it back (below).
3. `bree orgs create` creates the organization, with that person as its owner and Bree's principal inside it.
4. `bree invites create --email …` invites the next people, and prints the invitation's link. They open it, sign in, and join. No email has to be sent: the invitation matches on a verified email.

**Invitation links:**
- **A link is a way to the invitation, not a way in.** Whoever opens it still signs in, and joins only if one of their verified emails is the invited one. A forwarded link is useless to anyone else.
- **It works once, until the invitation expires.** Only its hash is kept, and creating the invitation again gives it a new link and retires the old one, so an owner who lost it gets another.
- **Bree can deliver it in Slack.** With `--slack @name` (or a member id), Bree sends the link as a direct message in the organization's connected workspace. Naming them in Slack proves nothing about them, for the same reason linking never matches on email. When sending fails, the invitation stands and the owner is told why, with the link to share instead.
- **After joining, the page offers the next step:** linking their Slack account in each connected workspace, and signing in the CLI.
- **The CLI still works without a link:** `bree auth signup`, then `bree invites accept`.

**CLI sign-in** is the OAuth device flow (RFC 8628) against the core (bree-cli design A1–A10). The browser pages are: sign in, approve the device (which names the client), and the result. They are the only web UI.

**Tokens:**
- A user's CLI session gets a short-lived access token (1 hour) and a refresh token (30 days, rotated on every use). Reusing a refresh token that has already been rotated revokes the whole session.
- Scopes come from the sign-in: `read` by default, plus `write` or `setup` on request.
- A session belongs to the user, not to an organization. Each request names its organization, and the core resolves the user's membership there.
- Sessions are listed by their client label and can be revoked.

**Global tables:** users, their emails, sign-in identities, sessions, device authorizations, setup codes and instance admins live outside organizations. Code reaches them only through `Repo.system/1`, for resolving who someone is and where they're a member. Invitations and memberships are organization rows, under row-level security like the rest.

## Consequences
- A team can start in Slack with no GitHub, and SSO can come later without migrating anyone.
- With closed signup, a self-hoster doesn't need an allowlist. Hosted or open signup would be a setting added later.
- **GitHub sign-in uses the install's GitHub App** ([ADR 0017](0017-git-providers.md)): one app per install signs people in, links their accounts and works in repositories. Nothing about it is configured; it's created through GitHub's manifest flow and kept in instance secrets.
  - **Who may create it:** a signed-in instance admin, or, before anyone can sign in, a browser approving a sign-up that carries a usable setup code. The setup code never leaves the CLI: the browser holds only the device code it's approving.
  - **Then sign-in:** GitHub returns to the core with the new app, and the core sends the browser straight on to sign in with it. GitHub doesn't let a manifest ask for account permissions, so the page after creation sends the app's owner to grant it read access to email addresses, which the core needs for verified emails. A sign-in without it says where to grant it.
  - **GitHub can't deliver webhooks to a private address.** An install on one (localhost, a private network) gets an app without a webhook; it signs people in and works in repositories, but hears nothing from GitHub until an instance admin runs `bree git app webhook` once the install has a public webhook URL. That sets the URL and a new secret through GitHub's API; GitHub's API can't turn a webhook on or choose its events, so the command names what to finish on the app's settings page.
- **Dev sign-in.** Development has a "dev" provider that takes any email. It exists only when dev routes are compiled in, so the flows can be tested without GitHub.
- **Open:**
  - Until OIDC or email codes ship, GitHub is the only provider a production install can offer, so in practice it's required. That must change before real use.
  - ~~Creating an organization doesn't yet provision its Substrate atespace, templates and credentials.~~ Resolved by [0012](0012-org-runtime-and-secrets.md).
  - Removing members, transferring ownership, and recovering an account when its only identity is lost.
