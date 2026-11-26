# 0011: People, sign-in and onboarding

**Status:** Accepted, 2026-11-26.

## Context
- Bree is for whole teams. PMs, designers and support people talk to her in Slack and Linear, and many of them have no GitHub account.
- Enterprises want their own SSO (Okta, Entra, Google), and self-hosters may not use github.com at all.
- The architecture already gives a person one global identity, with external identities linked to it, and organization memberships (architecture, Identity and multiplayer).
- The CLI is the first interface (ADR 0010). Onboarding has to work from it end to end, with a browser only where a person must consent.

## Decision
**GitHub is the first way to sign in. It is not required, and it is not what a Bree account is.**

**Model:**
- **User.** A person, global to the install, outside every organization. A user is a name and their verified email addresses. A user can't act until they're a member of an organization.
- **Sign-in identity.** A provider plus that provider's user id, linked to one user. GitHub is the first provider, and generic OIDC (covering Google, Okta, Entra and Slack) follows. A user can have several identities. Providers plug in without changing the model.
- **Membership.** A human principal in an organization belongs to exactly one user. It has a role: `owner` or `member`. Bree's own principal has no user.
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
- one of their verified emails has a pending **invitation**.

Otherwise, sign-in stops with "you need an invitation". An install can't be joined by anyone who merely has a GitHub account.

**Fresh install:**
1. The server starts with no organizations and logs a one-time setup code. An operator with server access can mint a new one at any time.
2. `bree auth signup --setup-code …` signs the person in and makes them an instance admin.
3. `bree orgs create` creates the organization, with that person as its owner and Bree's principal inside it.
4. `bree invites create --email …` invites the next people. They run `bree auth signup`, sign in, and accept the invitation. No email has to be sent: the invitation matches on a verified email.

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
- **Self-hosted GitHub sign-in.** Each install needs its own GitHub App (or OAuth app) credentials. GitHub's app-manifest flow can create the app from one URL the CLI opens. Until that exists, the credentials come from configuration.
- **Dev sign-in.** Development has a "dev" provider that takes any email. It exists only when dev routes are compiled in, so the flows can be tested without GitHub.
- **Open:**
  - Until OIDC or email codes ship, GitHub is the only provider a production install can offer, so in practice it's required. That must change before real use.
  - Creating an organization doesn't yet provision its Substrate atespace, templates and credentials. Agents in a new organization fail loudly until that lands.
  - The manifest flow for the GitHub App, and where the core stores the app's credentials (instance-level secret storage).
  - Removing members, transferring ownership, and recovering an account when its only identity is lost.
