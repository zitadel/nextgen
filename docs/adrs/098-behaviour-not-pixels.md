# ADR 098: Zitadel Owns Behaviour, Not Pixels

> **Status:** Accepted
> **Date:** 2026-12-11
> **Context:** [`docs/design/api/mcp-apps.md`](../design/api/mcp-apps.md)
> §1 and §7, decided in the UI-ownership debate of 11 Dec 2026
> **Related:** [ADR 040](040-tenant-login-templates-editable-config.md),
> [ADR 055](055-lit-only-login-surface.md),
> [ADR 057](057-login-customization-categories.md),
> [ADR 074](074-preview-releases-on-0x.md),
> [ADR 081](081-customer-hosted-login-and-oidc-provider.md),
> [ADR 090](090-sdk-public-api-standard.md)
>
> Numbered 098 on its branch, where the index check needs contiguous
> numbers; `main` already has a 098, so it is renumbered when it merges.

This ADR decides which parts of the UI around sign-in Zitadel ships and
which parts belong to the customer: the login, the account pages, consent,
approval, and the cards an MCP server shows in a chat host.

## Context

The login runs in the customer's application on the issuer's origin
(ADR 081). `<zitadel-login>` is one Lit element of about 2,500 lines that
holds both the flow's behaviour (start, submit, restart, mandatory gates,
signup proof of work, the WebAuthn ceremony, the return path, CSRF and
`X-Zitadel-Client`) and its look (Liquid templates, atoms, tokens). A
customer who wants a login that looks entirely their own has two ways
today: re-implement the flow API (ADR 057 §6), or eject atoms (override
ladder tier 4, a design). Both copy behaviour into code Zitadel cannot
update. The split is not clean in the code either: the WebAuthn ceremony
(`navigator.credentials`) lives in the `zl-passkey` atom, and the mandatory
gates are a DOM patcher over the Liquid output (`mandatory-gates.ts`), so
both are tied to the default renderer today.

Two things make that worse. New reserved steps arrive by package release
(ADR 081 §11, §14): approval is the next one, and it needs a user-verifying
passkey assertion bound to a nonce, the approval id and the context hash.
Copied flow code meets it with a rewrite, not a version bump. And MCP
Apps cards are a new UI surface where the host, not the customer, decides
most of the look.

## Decision

### 1. Behaviour ships as packages

Everything that decides what happens in a login, and everything that
handles a credential or a ceremony, ships as a package, so a fix reaches
every customer as a version bump (ADR 081 §13, ADR 074 §4 and `doctor`).
The behaviour in `<zitadel-login>` moves into a headless **login runner**:
start, submit and restart, the gates, signup proof of work, the WebAuthn
ceremony, the return path, the CSRF header and `X-Zitadel-Client`, plus a
schema-driven description of any step the runner does not know. That
description is complete enough to render the approval step generically
(its facts, the server-written text, approve and decline, the passkey
ceremony), so a renderer without an approval screen still works.

Two pieces move as part of this, not only the code in
`zitadel-login.ts`:

- **The WebAuthn ceremony moves out of `zl-passkey` into the runner.**
  `zl-passkey` becomes a view that asks the runner to run it. A renderer,
  default or custom or ejected, never calls `navigator.credentials` itself.
- **The runner enforces the gates.** It refuses to submit a step until the
  fields the server requires are present and, for consent and approval, the
  renderer has acknowledged that it showed the summary the server sent. The
  server still checks everything; the runner's gate stops a renderer that
  skips a field from sending a request the server would refuse anyway, and
  makes a renderer that hides the summary fail loudly in development.

Clients that cannot run the package (native apps, server-rendered pages
without JavaScript) use the public wire flow API, as today, and render
every step themselves, the approval step included. They carry the update
burden this ADR removes for everyone else, and the reserved steps they
must handle are listed in the contract (ADR 081 §11).

### 2. Pixels are the customer's

A **renderer** draws the steps the runner hands it. `<zitadel-login>` is
the default renderer, in web components so it runs in every framework the
SDKs wrap, and stays the one-tag start. A customer who wants their own
look writes a renderer on the runner, in any framework; that is what
ADR 057's fully custom model now means. Zitadel ships default pixels only
for the login, logout and session elements, and later an account
component, so a login works on day one and new steps render before a
customer builds anything. The account component is built on the `my` API,
not on the flow runner: it reads and changes the signed-in person's own
profile, passkeys, sessions and grants, and has no steps. The default secures nothing: the server's
checks and the passkey gesture do (mcp-apps.md §5).

### 3. The words are part of the API

The server writes the sentences a person must read correctly (what an
approval does, why the person in the chat cannot approve, that a decision
lapsed) and returns them with a stable key beside the typed facts. A
customer's renderer or card shows them, translates them by key, or
restyles them; it does not write them. The server writes them in the
locale the request asks for (`Accept-Language`, else the project's default
locale) and says which locale it used. Copy overlays cannot replace the
reserved keys of these sentences; a translation of them comes from the
server.

### 4. Cards are references

An MCP Apps card proves nothing (mcp-apps.md §1), and the host decides
structure and fonts. `@zitadel/sdk-resource/mcp` is headless: the
structured results, their JSON Schemas, the status tool and
`readDecision`. Zitadel publishes cards as reference code in
`apps/demo-shop` for customers to copy. They share design tokens and
wording with `@zitadel/components`, not its runtime. Zitadel's own MCP
server builds its cards in Go on the same results.

### 5. Customization

- Tokens, copy overlays, CSS parts and slots stay: they let one login
  look right in many applications without a deploy.
- Slots stay the way to make a small structural change, such as a
  disclaimer between the password field and the submit button. The
  default renderer offers a slot before and after each field group and
  each action row; a change slots cannot reach is a renderer on the
  runner.
- Server-stored Liquid templates are frozen at the default template:
  branding writes and `applyLoginConfig` refuse a new or changed template.
  Templates already stored, and revisions pinned to them, keep rendering
  until they are deleted; the freeze counts them first so the deletion
  decision has numbers. The default renderer keeps liquidjs, the sanitiser
  and the template validators internally for now. `zitadel branding eject`
  stops writing `login.liquid` and writes the renderer markup instead.
  Templates are deleted later if usage after GA shows nobody needs them.
- Eject (override ladder tier 4) copies the default renderer's markup and
  styles, never the runner. Ejected atoms keep calling the runner for the
  ceremony, the gates and submission.

### 6. The agent path

The skills tell a coding agent to drop in the default renderer; a custom
renderer is for a person who asks for their own look. The runner's
interface is a public contract beside the wire API, so a second renderer
(the `demo-shop` login) is built on it before it is frozen.

## Consequences

### Positive

- A security fix in the flow or a ceremony reaches custom logins as a
  version bump, not a rewrite.
- New reserved steps (approval, later ones) work in every login the day
  the package ships, through the generic rendering.
- A fully custom look no longer means re-implementing the flow API.
- MCP cards stay small, one file each, and follow each host's rules.

### Negative / Risks

- Extracting the runner from `zitadel-login.ts`, moving the ceremony out
  of `zl-passkey` and moving the gates into the runner is about 3 weeks,
  with the widget and its tests green on top.
- The runner's interface becomes a second contract to keep stable.
- Copied reference cards drift; the server-written text limits what can
  go wrong.
- Freezing Liquid takes away a shipped customization (ADR 040); pre-1.0,
  that is allowed.
- Slots cover small structural edits only; a customer who wants more
  writes a renderer, which is more work than editing a template was.
- Native and no-JavaScript clients do not get the runner and keep the
  update burden for reserved steps.

### Follow-on work

- Every UI SDK exports the runner, and every meta-framework SDK re-exports
  it beside the widgets (ADR 090).
- The runner is safe to import on the server: it touches no browser global
  at import time, so SSR builds load it (as `server.ts` entry points do
  today for the widgets).
- `X-Zitadel-Client` names the runner's package and version, and the
  renderer's when it is not the default, so `doctor` and support can tell
  which code ran a login.

## Amends

- ADR 040: Liquid is frozen at the default template.
- ADR 057 §1 and §3: the customization categories gain the renderer;
  Liquid templates leave the list of supported categories.
- ADR 057 §2 and §6: the fully custom model is a renderer on the login
  runner; the embedded model is `<zitadel-login>` on the same runner.
- ADR 081 §11: the list of reserved steps a wire-API client must render
  includes approval.
- ADR 081 §13: the login runner is where flow logic lives.
- [`override-ladder.md`](../design/branding/override-ladder.md) and
  [`templates.md`](../design/branding/templates.md): tier 4 copies
  renderer markup only; templates are frozen.

## Open questions

- Where the runner lives (a new package or `sdk-core`) and its name.
- The exact acknowledgement a renderer gives the runner for a consent or
  approval summary.
- An account component on the runner (profile, passkeys, sessions, the
  agents acting for the user, later consents): scope and order.
- Skills for the other framework SDKs, each proven by an agent-e2e lane.
- When to delete server-stored Liquid templates.
