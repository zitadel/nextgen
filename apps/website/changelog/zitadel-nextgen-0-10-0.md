---
title: Zitadel NextGen 0.10.0
summary: Every SDK gets one documented API under Zitadel names, each @zitadel/api call runs on its own client, the CLI turns on OAuth for your apps and ships their clients, and the login widget loads only what a page uses. Apps on 0.9.0 rename what they import from the SDKs.
date: 2026-11-30T10:41Z
pulls: [3321, 3392, 3378, 3371, 3386]
---

0.10.0 gives every SDK one documented API, brings OAuth for your apps to the CLI, and makes the login widget lighter. Install it with `npx @zitadel/cli@latest`, or run `zitadel upgrade` in a project. The server's and the console's changes have been live on preview.zitadel.com since they merged; a self-hosted server gets them with this release.

## What's new

- **One documented API in every SDK.** Every export has a reference and every exported type the `Zitadel` prefix, each framework SDK re-exports its widgets from `./components`, and the Angular and Vue widgets wait for an `async` handler before they navigate. The SDK proxy also closes a way for another site to sign a visitor in through it. [More](https://preview.zitadel.com/changelog/sdks-speak-zitadel)
- **Each API call on its own client.** Every `@zitadel/api` operation runs on the `ZitadelClient` you give it, so two clients on one page no longer share a token, timeout or abort signal, and a client's `onRequest` sees every request. [More](https://preview.zitadel.com/changelog/api-client-call-takes-its-client)
- **OAuth for your apps, from the CLI.** `zitadel settings oauth enable` turns a project's authorization server on, `zitadel deploy` ships the applications under `.zitadel/applications/`, and each project serves its signing keys at its `jwks_uri`. Sign-in through OAuth does not work end to end yet. [More](https://preview.zitadel.com/changelog/turn-on-oauth-from-the-cli)
- **Follow a sign-in through its events.** A correlation ID joins the requests of one sign-in, invitation or project claim, and `zitadel event list --filter correlation_id=…` and the console filter by it. [More](https://preview.zitadel.com/changelog/events-follow-one-sign-in)
- **A lighter login widget.** `<zitadel-login>` loads its template engine, its HTML sanitiser and the German or Italian texts only when a page first needs them, so every SDK's app stays under the bundlers' 500 kB chunk warning ([#3386](https://github.com/zitadel/nextgen/pull/3386)).
- **In the console.** See everyone with access to a project ([more](https://preview.zitadel.com/changelog/console-project-members)), invitations that always ask for a role ([more](https://preview.zitadel.com/changelog/invitations-ask-for-a-role)), a login flow drawn as a canvas ([more](https://preview.zitadel.com/changelog/console-flow-canvas)), and where each application comes from ([more](https://preview.zitadel.com/changelog/list-a-projects-applications)).
- **In the login.** A passkey sign-up says an email is taken before the browser saves a passkey ([more](https://preview.zitadel.com/changelog/passkey-sign-up-taken-email)), and the login stops asking for an email when users sign in by another field ([more](https://preview.zitadel.com/changelog/login-speaks-of-your-identifier)).
- **In the CLI.** `deploy` warns about SSO setups that cannot work ([more](https://preview.zitadel.com/changelog/deploy-warns-about-sso-that-cannot-work)), `setup` finishes when you press Enter at every question ([more](https://preview.zitadel.com/changelog/setup-finishes-on-enter)), and the anonymous usage data goes to Mixpanel again ([more](https://preview.zitadel.com/changelog/cli-usage-data-to-mixpanel)).
- **Fixes.** `zitadel setup` stays on the port your app's own dev server holds, and names any other process that holds it ([#3366](https://github.com/zitadel/nextgen/pull/3366)). `deploy` prints its diff once on a terminal ([#3434](https://github.com/zitadel/nextgen/pull/3434)), and `invitation create` says its link is shown only once ([#3357](https://github.com/zitadel/nextgen/pull/3357)). Building a release again with unchanged flows no longer stores a new release when a step declares a gate without `config` ([#3358](https://github.com/zitadel/nextgen/pull/3358)), and Chrome no longer flags the login's hidden username field ([#3316](https://github.com/zitadel/nextgen/pull/3316)).

## Upgrading from 0.9.0

- Upgrade a self-hosted server, then run `zitadel upgrade` to set every `@zitadel/*` package to `0.10.0`.
- Rename the SDK exports that said Nextgen, and update Angular to 19 or newer. `zitadel upgrade` does not rename them for you ([more](https://preview.zitadel.com/changelog/sdks-speak-zitadel)).
- Code that calls `@zitadel/api` directly creates a `ZitadelClient` instead of using the removed runtime setters ([more](https://preview.zitadel.com/changelog/api-client-call-takes-its-client)).
- Import `de`, `it` and `builtinLocales` from `@zitadel/components/locales`; the package root and `@zitadel/components/orchestrator` no longer export them. The widget still picks the page's language by itself ([#3386](https://github.com/zitadel/nextgen/pull/3386)).
- Stop passing `--dry-run` to commands that only read and `--server` to commands that never read a server, and match a dry run on `data.verb` ([more](https://preview.zitadel.com/changelog/cli-flags-only-where-they-apply)).
- Call `GET /projects/{project_id}/members` with `relation=admin` instead of the removed `GET /projects/{project_id}/admins` ([more](https://preview.zitadel.com/changelog/project-admins-endpoint-removed)).

Every change since 0.9.0 is in the [release notes on GitHub](https://github.com/zitadel/nextgen/releases/tag/v0.10.0).
