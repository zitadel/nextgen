# ADR 057: Login Customization Categories and Ownership

> **Status:** Accepted — 2026-10-24 (originally Proposed 2026-08-28; amended 2026-10-24: Zitadel-served login is dropped)
> **Date:** 2026-08-28
>
> **Amendment (2026-10-24):** the first iteration is built: console branding
> settings beside a live preview (#1247) and setup embedding the login while
> the eject catalog keeps widget structure (#1297). Translations stay a
> separate setting, tracked in
> [#1038](https://github.com/zitadel/nextgen/issues/1038).
>
> **Amendment (2026-10-24): Zitadel-served login is dropped.** The login UI
> is always the customer's: their application renders `<zitadel-login>`, or
> they build a fully custom frontend on the APIs. Zitadel is a backend API,
> as the [platform overview](../design/platform/overview.md) requires, and
> the server no longer ships a login page of its own (`/ui/login/`). Nothing
> sent users to that page, it ended a sign-in without creating a session,
> and the customer's origin is where the session cookie and passkeys live.
> The decision below names two presentation models; page chrome exists only
> in the customer's application.
>
> **Proposed amendment (2026-12-25):**
> [ADR 103](103-hosted-login-and-custom-domains.md) proposes to bring a login
> served by Zitadel back, on a hostname the customer owns.
> **Context:** Where each kind of login customization is authored, stored, and
> applied across the presentation models in
> [#678](https://github.com/zitadel/nextgen/issues/678). First visual
> milestone: [#936](https://github.com/zitadel/nextgen/issues/936).
> **Long form:** [`../design/branding/customization-strategy.md`](../design/branding/customization-strategy.md)
> **Relates to:** [ADR 040](040-tenant-login-templates-editable-config.md)
> (amends §5: page-layout catalog is not a widget-template catalog),
> [ADR 044](044-scaffold-embedding-posture-defaults.md),
> [ADR 045](045-copy-overlays-as-branding-revisions.md),
> [ADR 018](018-widget-owned-locale-resolution.md),
> [ADR 035](035-configuration-environments.md),
> [ADR 042](042-scaffolded-file-ownership-and-drift-detection.md)

## Context

Nextgen ships `<zitadel-login>` and three presentation choices: customer-
embedded login, Zitadel-served login, and a fully custom frontend. Those
are alternatives, not a required progression from embed to hosted SSO.

Without an ownership map, three different changes — a 1:1 split page with
marketing on the left, rounder buttons, a disclaimer between atoms —
collapse into one "template" or one settings screen. The first visual
iteration (#936) is **branding settings** (appearance) on embedded
components only. Translations is a different setting
([#1038](https://github.com/zitadel/nextgen/issues/1038)). Structure,
setup-template apply ([#1039](https://github.com/zitadel/nextgen/issues/1039)),
and Zitadel-served page chrome must not be smuggled into that ticket.

Existing decisions already cover pieces: branding revisions and the design
catalog (ADR 040), `page` vs `widget` posture (ADR 044), copy overlays
(ADR 045), host-page token precedence (the branding override ladder), and
locale on the element (ADR 018). They do not say which *kind* of
customization belongs on which surface, or which of those surfaces ship
first.

## Decision

### 1. Five categories, one home each

| Category | Home | Horizon |
| --- | --- | --- |
| **Page chrome** | The application around the component | Now (the customer's app) |
| **Widget appearance** | **Branding settings** — `--zl-*` / structured branding / element `appearance` | **First iteration (#936)** |
| **Widget structure** | The **widget template** (`login.liquid`), strict scope | **Later** |
| **Translations** | **Translations setting** — locale × key copy overlays; element `lang` / `locales` as the page override | Separate setting ([#1038](https://github.com/zitadel/nextgen/issues/1038)), not #936 |
| **Behavior** | The flow definition — never an appearance editor | Already owned by flows |

A split layout whose left pane is *customer content* is page chrome. A
disclaimer between the password field and submit is widget structure.
Button radius is widget appearance. Those must not share an authoring
artifact.

### 2. Two presentation models; runtime is orthogonal

**Customer-embedded** and **fully custom frontend** are choices
([#678](https://github.com/zitadel/nextgen/issues/678)). Cloud vs
customer-operated Zitadel server is a different axis and does not move a
knob between categories.

Embedded renders `<zitadel-login>` and reads the project's branding, copy,
flows, and later widget structure. Fully custom does not render the
component.

Zitadel-served login, the third model #678 named, is dropped (amendment
above): Zitadel serves no login page.

### 3. Widget template is strict structure; page chrome is the application's

A **widget template** (`login.liquid`) is advanced widget structure:
`<zl-*>` against the step payload, no page chrome. That file must stay
strict: loosening it for a left pane would loosen every embed.

It is **not** part of #936 and **not** written by `zitadel setup`.

There is no **page template**: with no Zitadel-served page, nothing needs
a Liquid document around the widget.

**Embedded.** Page chrome is application code wrapping
`<zitadel-login variant="widget">` (ADR 042). That file is not a Zitadel
template.

### 4. Project look travels on the branding revision; page-local look stays on the element

Widget appearance, later widget structure, and project translations are
project-scoped and live on the branding revision (ADR 040 / 045).
Embedders *may* also set host CSS and element properties (`theme`,
`variant`, `lang`, `locales`) for the current page; those win over server
branding and do not require `apply`.

Do not add a second appearance vocabulary on the element that duplicates
`branding.json`. New typed element sugar must map onto `--zl-*` / the
branding shape.

The first iteration is Console **branding settings** in #936.
Translations is a different setting (locale × key copy overlays, #1038).
CLI-to-Console handoff is out of #936.

### 5. Setup must not apply a widget template

An audit of the five shipped files
(`packages/config/defaults/branding/*/login.liquid`) is in the
[strategy doc](../design/branding/customization-strategy.md#what-the-shipped-designs-really-are):
`centered` is the bundled default; `split` / `split-right` / `hero` are
page chrome around a copy-pasted card; `minimal` is card-less widget
chrome. They are not five widget structures.

**Setup.** `zitadel setup --design` / the wizard must stop writing
`login.liquid` and must stop publishing branding revision 1. Setup embeds
the maintained component (new app: starting page; existing app: drop-in).
That correction is [#1039](https://github.com/zitadel/nextgen/issues/1039)
under #678, not #936. If a look picker remains, it writes **application**
files only.

**Later structure.** `branding eject` remains the opt-in for *structure*
and starts from the bundled default card, not from a catalog of page
layouts.

Already-ejected split/hero revisions keep rendering. This decision
retires them as the setup path, not as a runtime.

### 6. Fully custom frontend is a model, not an escape hatch

Atom eject and hand-composed atoms belong to the embedded model. Fully
custom frontend is the second model (APIs), not an escape hatch at the end
of the embed path.

## Consequences

- Product and Console can place a control by asking "which category?" and
  "which horizon?" rather than inventing a new store.
- #936 stays branding settings (appearance) on embedded components.
  Translations is a different setting (#1038).
- The widget template stays strict: it is structure inside the widget.
- Embedders keep a no-publish path (host CSS / element props).
- Setup-template apply and widget structure get their own issues.
- The server serves no login page; a sign-in UI always runs in the
  customer's application.
- Already-ejected revisions stay valid.

## Rejected alternatives

- **Keep a Zitadel-served login page.** Dropped by the amendment: nothing
  routed users to it, it created no session, and the customer's origin is
  where sessions and passkeys live.
- **Put the first visual milestone on the CLI.** #936 is Console;
  onboarding and CLI-to-Console handoff are out of scope there.
- **Put the split-with-content-left story in the widget template.**
  That file is widget structure. Page chrome is the app.
- **One settings blob for every visual change.** Page chrome, tokens, and
  atom order have different authors, publish paths, and trust boundaries.
- **Require `apply` for every appearance tweak.** Embedders matching a
  host design system would take a config release to change a radius.
- **Keep split/hero as Liquid so embedders can skip a wrapper.** Those
  files are wrappers.
- **Offer a served page-chrome editor to embedders.** They have an
  application.

## See also

- [#678](https://github.com/zitadel/nextgen/issues/678)
- [#936](https://github.com/zitadel/nextgen/issues/936)
- [#1038](https://github.com/zitadel/nextgen/issues/1038)
- [#1039](https://github.com/zitadel/nextgen/issues/1039)
- [`../design/branding/customization-strategy.md`](../design/branding/customization-strategy.md)
- [`../design/branding/templates.md`](../design/branding/templates.md)
- [`../design/branding/override-ladder.md`](../design/branding/override-ladder.md)
- [`../design/platform/README.md`](../design/platform/README.md)
