# MCP Apps: cards, consent and approval

> **Status:** Concept, 2026-12-11. Nothing here is built beyond what
> [`agent-authority.md`](agent-authority.md) §11 already ships.
> **Builds on:** [`agent-authority.md`](agent-authority.md) §3, §4, §8,
> §11,
> [ADR 081](../../adrs/081-customer-hosted-login-and-oidc-provider.md) §5,
> §7, §8, §11,
> [ADR 082](../../adrs/082-oauth-and-oidc-server.md) §3, §8, §10,
> [ADR 097](../../adrs/097-authentication-requirements.md).

This page says where Zitadel's UI lives when an agent works through MCP:
which cards a chat host shows, where a person gives consent, and where a
person approves what an agent asked for. It covers Zitadel's own MCP
server and the MCP servers customers build with `@zitadel/sdk-resource`.
Who may act for whom (a customer's own customers administering their
team) is a separate concern and is only named here (section 9).

## 1. The model

**LOCKED.** All UI lives in an application, built on the API. Consent,
approval and MCP cards are rendered by the customer's application, the
customer's login and the customer's MCP server. Zitadel is one more
customer: the platform project's application is the console, its login is
the console's sign-in, and its MCP server is Zitadel's MCP endpoint. What
Zitadel shows is what any customer could build on the same API.

**LOCKED.** A card shows and explains. The yes happens in a login. A card
never records consent or approval, never holds a credential, and never
runs a passkey. Consent and approval are steps of the login on the issuer
of the person being asked, reached by a top-level navigation in the
browser. Three reasons, none of which a host can change:

- a view runs on the host's sandbox origin, so a passkey bound to the
  issuer's origin can never match there;
- the person must see the address of the page they say yes on;
- the host, the model and every other server's cards are untrusted, and
  any of them can draw a lookalike card.

So styling is free: a card proves nothing. The one rule for a card is that
its link must be the URL the server issued.

**LOCKED.** Zitadel owns behaviour, not pixels. What Zitadel ships for
customers is the contract a UI needs and the code that runs it: the
operations, the login step payloads, the structured tool results, the
words that must be right, the enforcement behind them, and the packages
that drive a login (the state machine, gates, the passkey ceremony, CSRF).
Behaviour always ships as a package, so a fix reaches every customer as a
version bump. Pixels are the customer's: their cards, their pages, and,
when they want it, every pixel of their login. Zitadel ships default
pixels only for the login on the issuer (`<zitadel-login>`), and there
only as one renderer on the same runner a customer's own login uses. The
default is there so a login works on day one and new steps such as
approval render before a customer builds anything; it secures nothing,
since a customer may replace it (section 5: the receipt proves the
gesture, not the rendering). Cards need no default, so the cards Zitadel
publishes for customers are references to copy. The only other UI
Zitadel owns is its own application, the console, and its own MCP
server's cards, built on that same contract the way a customer would.
Section 7 has the packaging.

The words are part of the API, not of a card. The server writes the
sentences a person must read correctly (what an approval does, why the
person in the chat cannot approve, that a decision lapsed) and returns
them beside the typed facts, so a customer's own card cannot get them
wrong by drifting from a package release.

**LOCKED.** Zitadel stays special for:

1. **Zitadel's own operations that change a customer project's origins,
   login or trust**: today `setTeamConnection`, `setTeamTrustedIssuer`,
   `rotateApplicationClientSecret` and destinations; with section 5,
   origins and the entry points `applyLoginConfig` adds. The login being
   changed must not render its own approval, so these always approve on
   the platform issuer, in the console.
2. **Recovery.** `revokeDelegation` and removing an origin must stay
   approvable when the customer's application is down or hostile, without
   running customer code.
3. **The trust root.** The server runs the flow engine, the decision
   service and receipt signing for every project. No application builds
   that part.

## 2. Surfaces

| Surface | Who builds it | Who sees it | What it may do |
|---|---|---|---|
| Card in a chat host (MCP Apps view) | The customer (their MCP server); Zitadel for its own MCP server | The person in the chat | Read, explain, link out |
| Step in the login (consent, approval) | The customer (their login, on their issuer); Zitadel for the platform issuer | The person being asked | Say yes or no, with a user-verifying passkey |
| Page in the application (inbox, connected agents) | The customer, on the API; Zitadel for the console | Approvers, users managing their agents | Read, start a login step |
| Elicitation (URL mode) | The host, from the server's request | The person in the chat | Open the login step's URL |
| Notification (email, destination) | Zitadel, the customer | Approvers who are not in the chat | Link to the login step |

A host without MCP Apps gets the same tool results as text. A host without
URL-mode elicitation gets the link in a tool result.

## 3. Cards

A card is an MCP Apps view: one self-contained HTML file served as a
`ui://` resource with MIME type `text/html;profile=mcp-app`, linked from a
tool through `_meta.ui.resourceUri`, with an empty `_meta.ui.csp`. It reads
through the host with the connection's own credential and may call only
tools whose `_meta.ui.visibility` includes `app`, which are read tools. It
sets project text as text, never as HTML.

### Zitadel's MCP server (exist, agent-authority.md §11)

- `user` (`getUser`, `getMyUser`): the user, their teams, passkeys,
  sessions and the agents acting for them.
- `events` (`listEvents`): the page of events, newest first.
- `who-allowed` (`getDelegation`): the chain behind an agent's act, and
  the `revokeDelegation` call for the agent to make.

These stay in Go. An **approval status** card for Zitadel's own
operations is added beside them in Go, on the same structured result as
the customer's card below (a mock in the Mercury style: hero status,
two-line rows, one link, no approval inside the card).

### On a customer's MCP server

`@zitadel/sdk-resource/mcp` gives a customer's server the data for these
cards (section 7); the cards themselves are the customer's. The MVP
branch ships one as a view in the package today; section 7 moves it to
`apps/demo-shop` as a reference.

- **Approval status** (exists as `ui://zitadel/approval`). Shows a pending decision in plain words, the rule and
  `given`/`required`, and who may approve. It shows the link to the
  approval only when the result's `can_approve` is true; otherwise it is
  a status card and says the approvers were told. Follows the status and tells the host when it is granted.
  It says so when the person in the chat may not approve (`apv.self`) and
  when a decision lapsed.
- **Needs more access** (OPEN). MCP's scope step-up is HTTP: the server
  answers `403` `insufficient_scope`, and only the host can re-authorize
  its own client, so no card renders there and no link from the server
  helps. A card fits only where a tool finds a missing scope itself and
  answers with a tool result: it names the scopes in the consent screen's
  own words and has no link.
- **Receipt** (OPEN). A granted or refused decision with who approved and
  by which method, from the receipt's claims. Useful for the person on
  call; not needed for the MVP story.

A "connected agents" card for a customer's own MCP server has no data path
yet: the customer's server holds a token for its own API only. Zitadel's
`user` card already shows a user's agents.

### Explanation goes in the ask, not only in the card

A host renders a tool's view with the tool's result, so on a host that
supports URL elicitation, a "what changes" card would appear after the
person approved. The words that explain the ask go in three places, from
one source: the elicitation message, the approval step, and the card.

## 4. Consent

**LOCKED** (ADR 081 §5, §11). Consent is a reserved step of the
customer's login, rendered in the customer's application on the issuer's
origin, styled like the rest of sign-in. The host opens it in the browser
during the OAuth flow. No card renders it: the person must see the
application's address, and the authorization endpoint takes the
navigation rules of ADR 081 §8.

**RECOMMENDED.** Consent also happens mid-chat, when a token lacks a
scope: the server answers `insufficient_scope` and the host re-authorizes,
which lands on the same consent step. The choose-your-scopes amendment to
ADR 082 (2 Dec 2026) applies unchanged.

## 5. Approval

### Where the approver says yes

| Decision recorded on | Approved on | Rendered by |
|---|---|---|
| A customer's API (their `decided` calls) | The project's issuer | The customer's login, approval step |
| The platform (Zitadel's own operations, on any project or the person's own account) | The platform issuer | The console's sign-in, approval step |

**RECOMMENDED.** Approval becomes a third reserved login step, beside
`consent` and `account_choice` (ADR 081 §11). Shop's approver approves on
`shop.example` with a passkey for `shop.example`. The step needs no OAuth
client, so the approval client built into every issuer and
`getApprovalSignIn` go away. The console's approval becomes the same step
in the platform login; until then the MVP's console route stays as the
contract describes it. As for any reserved step, a login release that
predates the step fails it (ADR 081 §11) rather than falling back.

What the server enforces:

- entry only by a top-level navigation to an issuer endpoint, which sets a
  cookie-bound handle, as for consent (ADR 081 §8); the accepting call is
  refused when `Sec-Fetch-Site` is absent or not `same-origin`. This stops
  cross-site forgery only: a script on the issuer's origin can navigate
  and call the flow actions itself (ADR 081, risks). Only the passkey
  gesture stands against the page;
- a user-verifying passkey assertion for each approval. Its challenge is
  a hash of a single-use server nonce, the approval id and the context
  hash; the nonce is bound to the flow cookie and lives 5 minutes. The
  assertion is stored in the receipt. This replaces "signed in within the
  last 5 minutes";
- a passkey registered after the approval was asked does not count;
- `approve` and `decline` only as flow actions, never with a bearer token;
  `getApproval` stays a read;
- the approver relation, `apv.self`, one answer per person and the step's
  payload all computed on the server, never taken from the page;
- the receipt records the method, the origin and the deployment.

The SDK's login sets `frame-ancestors 'none'` on the login path, and
`doctor` checks it; the server cannot, because the customer's application
serves the page.

What this weakens, and the contract should say: the receipt proves a
gesture on that origin, not what the person was shown or told. A page can
show "refund $5" for a $5,000 decision, or any other pretext for the
gesture. That adds no new trust boundary, because that origin already
controls the customer's API, but Zitadel's own operations keep the
stronger property because the console renders them.

Two methods are weaker, and the receipt names them:

- User verification is asserted by the authenticator. A software
  authenticator, or an unlocked password manager in a browser an agent
  drives, gives it with no human. A rule may require attested
  authenticators.
- The company identity provider. One upstream round trip per approval,
  with `max_age=0` and the approval id in the state, so one sign-in never
  approves two asks. With a live session at the identity provider, a
  compromised page or an agent driving the browser can still finish it
  with no human gesture. OPEN: whether the default rule refuses this
  method for a customer API's decisions.

### The approver reads what they approve

**RECOMMENDED.** Today the console shows Zitadel's own operations as
`project_id`, `method`, `path` and `request_sha256`. The server derives
typed facts from the request and stores them with the decision, and every
approval step (console or customer) renders them in words: "adds client
`shop-web` with redirect `https://shop.example/callback`", "lets people
from `okta.acme.com` sign in to team Acme". Next to a client's self-chosen
`client_name`, it shows the client's verified id or domain. The request
hash stays the binding.

### What asks

**RECOMMENDED.** The list in agent-authority.md §4 stands, with two
additions, both for projects in `production` mode with a primary
deployment (`sandbox` projects stay free, and project rules may loosen
the default):

- `addProjectOrigin` and `removeProjectOrigin` ask on every such project,
  not only on the platform or for a token issued on an identity
  assertion.
- `applyLoginConfig` asks when its diff adds an entry point: a sign-in
  method, an identity provider, a client, an API, a redirect URI or an
  origin. Changes to rules or approvers ask too. Undo
  (agent-authority.md §7) already classifies these. The approval binds to
  the base config version as well as the hash, because the config is a
  partial patch and an approval lives 24 hours. The server does not try
  to decide whether a change loosens a policy.

### Host approval is not approval

A host's "allow this tool" click and a form-mode confirm are UX. Neither
is recorded as an approval method, and neither satisfies `ask`. Tools set
honest `readOnlyHint` and `destructiveHint` so hosts that gate on
annotations (ChatGPT, Gemini) ask at sensible times. A destructive call
that also needs an approval gets the approval only, not a confirm first
(section 8).

## 6. Channels

Pick the channel by who may approve, then by what the host supports.

**The person in the chat may approve** (Zitadel's own operations, where
the person acted for may approve their own agent's act):

1. URL-mode elicitation (protocol `2026-07-28`, `elicitation.url`);
2. the approval card's button (`ui/open-link`);
3. the link as text in the tool result.

**The person in the chat may not approve** (a customer API's decisions,
where `apv.self` excludes them):

1. Zitadel notifies the approvers from `authz.decision.asked`, with a
   link to the approval step. The message shows server-derived facts
   only, never text the caller supplied. Notifications are digested, and
   pending asks per caller are capped. A project without a destination
   still tells its approvers.
2. `listApprovals` and an inbox page in the customer's application (and
   the console). A batch approval lists each ask and signs one challenge
   over the sorted approval ids and context hashes, at most a fixed
   number per batch.
3. In the chat, the approval card is a status card: who was asked, and
   that the agent will be told.

**Nobody is at the chat** (headless and scheduled runs show no
elicitation):

- the tool result says pending, with `retry_after`, and tells the agent
  not to poll;
- a granted approval stays usable until the ask's `expires_at`; the
  5-minute window of agent-authority.md §3 starts at the retry, so an
  approval given hours later is not lost;
- operation rules can pre-authorize, bounded by client, operation,
  target and expiry;
- Zitadel's notification reaches the approvers anyway;
- a rule may make a token issued on an identity assertion fail fast
  instead of asking.

**The retry.** The first retry after a person accepts an elicitation is
nearly always still pending. A retry that carries the state the server
issued with the ask is held as a long poll that ends when the approval
closes, at most 25 seconds, and the server does not send the link again.

## 7. Packaging

**LOCKED (2026-12-11, ADR 098 §4).** `@zitadel/sdk-resource/mcp` is headless. It gives a
customer's MCP server what a card needs and no card:

- `structuredContent.approval` on a pending result: the ids, the status,
  the typed facts, `retry_after`, and the server-written sentences
  (section 1), with a stable key for each so a customer can translate or
  restyle the text;
- the app-only status tool, named by the customer, and `readDecision`;
- a JSON Schema for each structured result, so a customer's card is
  checked against the contract rather than against our HTML.

Zitadel's own MCP server builds its cards on the same results. It has
no approval card today; its own operations ask through URL elicitation or
a link (section 6). It gets an approval status card in Go (section 3),
which a host without URL elicitation shows next to the link.

**LOCKED (2026-12-11): behaviour ships as packages; pixels ship as a
default only on the issuer's login.** The question was answered once for
MCP cards and login steps. Three options were weighed: A, contract only;
B, contract plus reference code to copy; C, contract plus a themable
default package (what the MVP branch has). The answer is C for the
login's behaviour and its default look, and B for cards.

**Login steps.** The behaviour in `<zitadel-login>` moves into a headless
login runner package: start, submit and restart, the mandatory gates,
signup proof of work, the WebAuthn ceremony, the return path, the CSRF
header and `X-Zitadel-Client`, plus a schema-driven description of a step
the runner does not know. Two pieces live outside `zitadel-login.ts`
today and move too: the ceremony (in the `zl-passkey` atom, which becomes
view-only) and the gates (a DOM patcher over the Liquid output, which the
runner replaces by refusing to submit until required fields and the
consent or approval summary are acknowledged). Native and no-JavaScript
clients keep using the wire flow API and render every reserved step,
approval included, themselves. `<zitadel-login>` becomes the default renderer
on that runner and stays the one-tag start. ADR 057's fully custom model
means a renderer on the runner, not a reimplementation of the flow API.
The reason the login is not B: the approval step (section 5) is a
user-verifying passkey assertion bound to a nonce, the approval id and
the context hash, on the issuer. Copied login code made before a step
existed would need a rewrite to pass it; a runner needs a version bump,
which `doctor` and the security floor already push (ADR 081 §13, ADR 074
§4 exact pins). ADR 081 §13 also keeps flow logic out of code the
customer owns. The runner's description of an unknown step must be
complete enough for a generic rendering of the approval step (the facts,
the server-written text, approve and decline, the passkey ceremony), so a
custom renderer that never added an approval screen still works.

**Cards.** Cards are B. A card proves nothing (section 1), so a stale
copy is cosmetic, not a security problem. Hosts also dictate the look:
Claude's MCP Apps guidelines require the host's style variables for
structure and allow brand only in accents, and ChatGPT forbids custom
fonts. The MVP branch's approval view moves from the package to
`apps/demo-shop` as a reference. View URIs on a customer's server carry
the customer's name, not Zitadel's.

**Customization.** Tokens, copy overlays, CSS parts and slots stay: they
let one login look right in many applications without a deploy.
Server-stored Liquid templates are frozen at the default template and
deleted later if nobody uses them; a structural change is a custom
renderer on the runner; a small one (a disclaimer between two fields) is
a slot. Stored templates keep rendering until deleted. The override
ladder's tier 4 (eject) stays, but copies only the default renderer's
markup and styles, never the runner: ejected atoms ask the runner to run
the WebAuthn ceremony, enforce the gates and submit, so behaviour fixes
still arrive as a version bump.

**The agent path.** The skills tell a coding agent to drop in
`<zitadel-login>` (and, once it exists, the account component); a custom
renderer is for a person who asks for their own look. The agent's speed
comes from the packaged behaviour, and the tag is the shortcut on top of
it. Two gaps remain for "any web application": an account component on
the same runner (profile, passkeys, sessions, the agents acting for the
user, later consents), whose operations exist on the API (`getMyUser`,
`updateMyUser`, `listMyPasskeys`, `listMySessions`, `listMyConsents`)
but no UI, built on that API rather than on the flow runner; and skills
beyond Next.js. Every `packages/sdk-*` already ships a `SKILL.md`; the
gap is serving them through the MCP server (which lists only
`zitadel-nextjs` today) and proving each one with an agent-e2e lane.

The full decision, with what it amends, is
[ADR 098](../../adrs/098-behaviour-not-pixels.md).

Whatever is published shares design tokens and wording with
`@zitadel/components`, not its runtime: Lit, liquidjs and dompurify do
not belong in a one-file view. Web components stay the format of the
default renderer, since they run in every framework the SDKs wrap.

The runner's interface is a second public contract beside the wire API.
Before it is frozen, a second renderer (the `demo-shop` login) is built on
it, so it does not leak the widget's assumptions.

## 8. Changes this needs

### To the contract (agent-authority.md)

- §3: a granted approval stays usable until the ask's `expires_at`; the
  5-minute window starts at the retry.
- §4: `approval.url` is the approval step on the issuer of whoever may
  approve. Drop the approval client and `getApprovalSignIn`. `approve`
  and `decline` become flow actions. A passkey assertion per approval
  replaces the 5-minute rule, and the weaker methods are named. Zitadel's
  own operations always approve on the platform issuer. Add
  `listApprovals`, batch approval and approver notification. Add the
  origin and `applyLoginConfig` asks. Drop "approval inside the
  customer's product comes later".
- §4, MCP: a pending result carries `retry_after`; the held retry.
- §8: `ZitadelApprovalPending.url` is on the application's origin and its
  tool result carries `retry_after`, the typed facts and the
  server-written text; `./mcp` is headless, with a schema per result.
- §11: the approval view is the customer's, with a reference in
  `apps/demo-shop` (section 7), not part of the SDK.
- "Not in the MVP": remove "approval inside the customer's product".

### To ADRs

- ADR 081: §7 reserve an approval entry path on the issuer; §8 the
  approval handle (navigation only, cookie-bound); §11 approval as a third
  reserved step, with a documented payload and a passkey assertion per
  approval; §13 and §14 the step is flow logic that generated code never
  owns and ships by package release; §13 names the login runner as where
  flow logic lives; risks: page code on the issuer can accept consent and
  misrender an approval.
- ADR 082: §3 no built-in approval client; §8 consent points to ADR 081
  §11; §10 the MCP approval URL is the approval step on the issuer.
- ADR 057: §2 and §6, the fully custom model is a renderer on the login
  runner; the embedded model is `<zitadel-login>` on the same runner.
- Branding docs (`docs/design/branding/`): `templates.md` and ADR 040
  freeze Liquid at the default template; `override-ladder.md` limits
  tier 4 (eject) to the default renderer's markup.
- The freeze is a server change too: branding writes and
  `applyLoginConfig` refuse a template other than the default, and the
  `zitadel-login-config` skill stops offering templates.

### Packaging on the MVP branch (section 7)

| Change | Effort |
|---|---|
| Move `approval-view.ts` to `apps/demo-shop`. `./mcp` keeps `structuredContent.approval`, a status tool the customer names and `readDecision`, adds a JSON Schema per result, and stops hard-coding `ui://zitadel/approval` | 2 to 3 days |
| Extract the login runner from `zitadel-login.ts` (a new package or `sdk-core`), with the widget and its tests green on top | 2 to 3 weeks |
| The approval step in the runner, its generic fallback and the widget | About a week, after the server work |
| Build the `demo-shop` login as a second renderer on the runner before freezing its interface | Part of the runner work |
| The account component on the runner (profile, passkeys, sessions, agents) | Not estimated |
| Skills for the other framework SDKs, each proven by an agent-e2e lane that adds login, registration and the account page with no person | Not estimated |

### Fixes on the MVP branch (PR 3836), independent of the above

- The URL elicitation sets `elicitationId`, which `2026-07-28` removed
  ([changelog](https://modelcontextprotocol.io/specification/2026-07-28/changelog),
  SEP-2106). Correlate on `requestState` or the request hash.
- `confirm` is skipped whenever `inputResponses["approve"]` is present,
  even when the server never asked. Tie the skip to a `requestState` the
  server issued.
- Destructive operations that also ask (`deleteGrant`, `revokeDelegation`,
  `deleteDestination`, `removeProjectOrigin`) prompt twice, and
  `cannotAsk` refuses them on older clients before the approval is tried.
  The MCP layer cannot know an approval follows, so ask the API first
  whether the call asks, and send only the approval when it does.
- The approval view treats status `unknown` (allowed, then expired with
  no outcome) as granted and tells the agent to call again. It should say
  the decision lapsed.
- Hold a pending retry (section 6) instead of answering at once.

## 9. Not on this page

**A customer's MCP server acting in Zitadel for the customer's own
customers** (Acme, a business customer of Shop, has its admin add users to
Acme's team through Shop's MCP server) is an authorization question
first. Main accepts a person's access token only from the platform
issuer, and a project's teams have no admin role, so today Shop does it
with its project secret and Zitadel's events name the secret, not Acme's
admin. That needs a project's issuer accepted on team-scoped operations
(or token exchange with `act`), team roles for a project's users, and the
cover check (ADR 094 §4). Once it exists, its tools ship as an embeddable
toolset in `@zitadel/sdk-resource/mcp` with the cards above, and its
approvals use the approval step from section 5.

**Credential ceremonies** (password, passkey, SSO setup) are flows in the
customer's login. An agent starts them and hands over a link, by URL
elicitation or `ui/open-link`, as for approval. Form-mode elicitation must
not ask for secrets, and a view cannot run a passkey for the issuer.

## 10. Open

- The approval step's name and payload in the flow-definition
  meta-schema.
- Which issuer `approval.url` names when a project has several primary
  origins and the approver's passkey belongs to another one.
- A `confirm` level below `ask`, recorded as client-asserted, for
  customers who want less friction. It would never satisfy `ask`.
- Notification channel: Zitadel's own email, or only through destinations.
- Whether the default rule refuses the identity-provider method for a
  customer API's decisions.
- A2UI next to MCP Apps for native rendering in Gemini, or wait for the
  MCP Apps working group's interop work.
- Where the login runner lives (a new package or `sdk-core`) and its
  name.
- When to delete server-stored Liquid templates, from usage after GA.
- The full list of sentences the server writes (section 1). How they are
  translated is decided in ADR 098 §3: the server writes them in the
  requested locale, with stable keys, and copy overlays cannot replace
  them.
