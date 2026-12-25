# Demo: sign-in through a Team's own identity provider

This demo runs on your machine. It is not a product feature and it is not
merged.

## What the demo shows

Acme is a customer of a SaaS app. Acme's people get a link to the app that
carries Acme's Team id. The app's login page then shows a button for Acme's
own identity provider, "Acme Okta".

The app offers sign-in only through a provider. There is no email field and no
password anywhere.

Maya works at Acme. Her first sign-in through that provider registers her and
makes her a member of the Acme Team. Her second sign-in is a normal returning
sign-in. A person who opens the public sign-in, with no Team in the link, gets
no way to sign in. The login page says: "No sign-in method is available here.
Use the sign-in link from your organization." The same page shows for a Team
id the server does not know.

Everything runs against a real local Zitadel server built from this checkout.
The demo app is `apps/demo-next`.

## Prerequisites

- Node with the major version in `.nvmrc` (run `nvm use` in the repository root).
- pnpm through corepack: `corepack enable`, then `pnpm install` in the
  repository root.
- Go, to build the server and the mock provider.
- Docker is not needed.

## Run it

```sh
nvm use
pnpm install
pnpm run demo:team-connections
```

The first run builds the server and takes a few minutes. When it is ready it
prints the two links and Maya's credentials. Press Ctrl+C to stop everything
it started.

You can run the command again later. It reuses the project, the Team and Maya
from the first run.

| What | Port | Change it on the first run with |
| --- | --- | --- |
| The app (`apps/demo-next`) | 3020 | `DEMO_APP_PORT` |
| The local Zitadel server | 8780 | `DEMO_SERVER_PORT` |
| The mock provider "Acme Okta" | 8781 | `DEMO_MOCK_PORT` |

When a port is taken, the command stops and says which one.

## Click path

1. Open http://localhost:3020/. The start page has two links.
2. Click "Acme's link". The login page shows only the button "Continue with
   Acme Okta". Click it.
3. The mock provider shows its form. Sign in as Maya: username `maya`,
   password `acme-demo-pass`.
4. The app shows who is signed in and their Teams: Acme. To sign out, click
   the round button with Maya's initial, then "Sign out".
5. Click "Acme's link" again and sign in as Maya again. This is a returning
   sign-in: no new user is created.
6. Sign out and click "Public sign-in". The login page has no field and no
   button. It says that no sign-in method is available here.

The provider's page is a plain form. It does not look like Okta.

## Reset

To make Maya a new person again, sign out in the browser, then run this in a
second terminal while the demo runs:

```sh
pnpm run demo:team-connections:reset
```

It deletes Maya's user. Her next sign-in through Acme's link registers her
again.

To start from zero, stop the demo and delete the folder
`demo/team-connections/state`. The next run sets everything up again, with a
new Team id. The run script asks you to do this when the folder holds a setup
from an older version of the demo.

## What is a stand-in

The server does not have Team connections yet
([ADR 102](../../docs/adrs/102-team-connections.md)). The demo uses three
stand-ins:

1. **The button.** The button comes from a flow definition for the Acme Team
   and a normal project connection, not from a Team connection. The run script
   cuts both login flows down to sign-in through a provider. The provider is
   offered only in the second flow, `acme-login`, whose audience is the Acme
   Team. When a sign-in starts with the Acme Team id, the server picks that
   flow. Every other sign-in gets the default flow, which offers nothing.
2. **The text on an empty sign-in.** No story of the epic has this text yet.
   The login widget shows it on any step that has no field, no action and no
   provider, for every reason alike, so it does not tell whether a Team exists.
   `deploy` refuses a step with nothing in it, so the default flow's entry step
   keeps the routes for a provider sign-in, with no provider to start one. The
   demo app also hides the widget's subtitle "Enter your email to continue".
3. **The membership.** The server does not add Maya to the Team. The demo app
   does it after the sign-in, on its own server, with the project secret: when
   the signed-in person has an account at "Acme Okta" and is in no Team, the
   app adds them to the Acme Team. This is not in the same transaction as the
   registration.

What this means:

- Maya's user belongs to the project. It is not owned by the Acme Team.
- A member who was removed from the Team is added again at their next sign-in
  through Acme Okta.
- The provider is a project connection. The project could offer it in any
  flow, not only Acme's.

## Where does the Team id come from

The app creates the Team when it onboards the customer. It stores the Team id
with its own customer record. It puts the id in the link it gives the
customer's people. In this demo the run script creates the Team and hands its
id to the app.
