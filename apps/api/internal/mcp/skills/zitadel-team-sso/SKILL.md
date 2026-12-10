---
name: zitadel-team-sso
description: >-
  Connect a business customer's own identity provider (Okta, Microsoft Entra,
  Google Workspace or any OIDC provider) to that customer's team, so its
  people sign in to the app through it, or let an agent platform such as
  Claude act for them with an identity assertion (ID-JAG). Live at once,
  with no login config change per customer. Read it before
  setTeamConnection or setTeamTrustedIssuer.
---

# Connect a customer's Okta to their team

Each business customer is a team of the project. Its own OIDC provider is
the team's connection: `setTeamConnection` writes it, and it is live when the
call returns. There is one per team. People whose email is in the
connection's `domains` sign in through it, and a person new to the project
gets an account owned by the team, as an active member of it.

How a member signs in, once the team has a connection:

```mermaid
sequenceDiagram
    actor Hana as Hana (Acme)
    participant Shop
    participant Zitadel
    participant Okta as Acme's Okta
    Hana->>Shop: Sign in
    Shop->>Zitadel: createFlow (hint.team_id = Acme's team)
    Zitadel-->>Hana: Email step, offers "Sign in with Acme"
    Hana->>Zitadel: hana@acme.com, picks Acme
    Zitadel->>Okta: Authorization request (the team's connection)
    Okta-->>Zitadel: Code, then ID token (sub, email, email_verified)
    Zitadel->>Zitadel: Find the user linked to (connection, sub), else create one in Acme's team
    Zitadel-->>Shop: Signed in as Hana's user
```

## Once per project: offer team connections in the login flow

Skip this when `getLoginConfig` shows a flow step with
`"team_connections": true`.

`applyLoginConfig` with the login flow whole (see
skill://zitadel-login-config/SKILL.md). On the steps shown after the person
typed their email, `password` and `register` in the default flow, add
`"team_connections": true` and these transitions, `done` being the step with
`complete`:

```json
"sso_authenticated": {"target": "done"},
"sso_user_not_found": {"target": "register-sso"},
"user_already_exists": {"target": "sso-conflict"}
```

and add the `register-sso` and `sso-conflict` steps of
skill://zitadel-login-config/references/sso.md, with `"team_connections":
true` on `sso-conflict` in place of its `sso_providers`. The step then offers
one more button, the connection of the team whose `domains` hold the typed
email's domain. A page that knows the customer can pass
`hint.team_id` to createFlow instead, and the step offers that team's
connection whatever email is typed.

## Per customer

1. **The team.** `queryTeams` to find the customer's team, or `createTeam`
   with the customer's name. Note its `id`.
2. **The redirect URI.** `getTeamConnection` answers
   `404 team.connection_not_found` for a team without one; the redirect URI
   is `<primary origin>/__nextgen/idp/team.<team id>/callback`, one per
   primary origin of the project (`getProject` lists them). The customer's
   admin registers a web app (OIDC, authorization code) at their provider
   with it, and gives you the issuer, the client id and the client secret.
   Ask the user for them; never invent one. In Okta the issuer is the org
   URL, `https://<org>.okta.com`; in Entra it is
   `https://login.microsoftonline.com/<tenant id>/v2.0`, and the app
   registration must add the optional ID token claims `email` and
   `xms_edov`: Entra sends no `email_verified`, and without `xms_edov` the
   connection signs in existing people only and creates no one.
3. **The connection.** Confirm with the user, then `setTeamConnection` with
   `team_id` and a `body`:

   ```json
   {
     "template": "okta",
     "display_name": "Acme",
     "issuer": "https://acme.okta.com",
     "client_id": "0oa1b2c3d4e5f6g7h8i9",
     "client_secret": "<from the customer>",
     "domains": ["acme.com"]
   }
   ```

   `template` is `okta`, `entra`, `google` or `oidc`; it names the button and
   fills the claim mapping (`email` from `email`, verified by
   `email_verified`, or by `xms_edov` for `entra`). Take the secret from the user or their secret store and
   write it nowhere else: it is stored encrypted and never returned. The
   answer's `redirect_uris` are the ones to register; check they match.
4. **Check it.** Ask the customer's admin to sign in with an account of the
   domain. `listEvents` with `event_type` `team.connection.updated` shows the
   change; `auth.sso.*` events show each sign-in through it.

## Changing it

`setTeamConnection` again, with the whole connection. Leave `client_secret`
out to keep the stored one; send it to rotate. `"enabled": false` turns it
off at once: no one signs in through it, a sign-in already at the provider
fails, and the people's accounts and team memberships stay. `issuer` cannot
change (`idp.field_immutable`): the people linked to the provider's subjects
would point at another provider.

## Let the customer's agents act for their people (ID-JAG)

An agent platform the customer runs, such as Claude with managed
authentication, signs an identity assertion (an ID-JAG) for the person who
uses it, and its client trades it at the project's token endpoint
(`grant_type=urn:ietf:params:oauth:grant-type:jwt-bearer`) for a token to
one of the project's APIs. No sign-in page, no consent, no refresh token:
the client asks for a new assertion instead. Each token stands under an
`id_jag` delegation (`listDelegations`).

The project trusts two kinds of issuer:

- **The team's connection.** Its provider's issuer is trusted while the
  connection is enabled, and its assertions find the person as a sign-in
  through it does.
- **A trusted issuer of the team**, for a platform that is not the
  customer's provider, such as Claude. Ask the user for the issuer: in
  Claude it is in the organization's admin settings,
  `https://identity.anthropic.com/issuers/<id>`. Never invent one. Confirm,
  then `setTeamTrustedIssuer` with `team_id` and
  `{"issuer": "<issuer>"}`. Its assertions find the person by email among
  the team's active members only; nobody is created. `tenant_id` in the
  answer is the team's id: an assertion that names `aud_tenant` must name
  it.

The assertion's `aud` must be the project's issuer on one of its origins,
`<primary origin>/oauth/<project id>` (or under `/__nextgen` through the
SDK proxy), the same one the app's metadata names. A client that holds no
secret, such as one with a metadata document, gets tokens only for an API
with `third_party: true`; a declared client needs the jwt-bearer grant in
its `grant_types`.

`"enabled": false` on either turns the issuer off: its assertions are
refused at once and every delegation it granted is revoked (reason
`issuer_disabled`), which ends the tokens issued under them.
`undoLoginConfig` ends them too when it undoes the version that was live
when they were granted (reason `config_undone`), as it does for sign-ins.

### Claude managing Zitadel itself

A company's Claude organization can reach this MCP server for its people
the same way: the trusted issuer goes on a team of the platform project,
the project the people who run Zitadel belong to. Ask the user for the
issuer and which team; confirm, then `setTeamTrustedIssuer` on that team.
Only that team's active members, matched by email, get a token, and only
for this MCP server. A team connection of the platform is never trusted
for it.

Such a token holds no more than the person: its scopes are a ceiling over
their own grants, as for a personal access token. What lets someone in or
locks someone out (creating a grant, invitation, team membership, personal
access token, destination or client secret, setting a password, revoking a
delegation, setting a team's connection or trusted issuer, adding or
removing an origin) answers `403 auth.approval_required` with an
`approval_url`: the person, signed in afresh, or an admin of the project
approves it there, and the same call sent again goes through once. The
platform project's own login config answers it with no `approval_url`: tell
the user to change it signed in, in a session of their own. A customer
project's login config is open to it, within the person's grants.

## What it never does

- It creates an account only for an email in `domains` that the provider
  says is verified, and the team owns that account.
- An account that already has the email, made another way, is never taken
  over: the person proves that account with its own method first.
- A domain belongs to one team of the project: another team's is refused
  with `409 team.connection_domain_taken`. So does an issuer: another
  team's connection with the same issuer is refused with
  `409 team.connection_issuer_taken`, since identity assertions of that
  issuer find the team by it. An issuer is trusted once per project:
  `setTeamTrustedIssuer` with an issuer another team trusts, or a
  connection has, is refused with `409 team.trusted_issuer_taken`. Only someone who may write the
  project's identity providers sets a connection, since it lets people in.
