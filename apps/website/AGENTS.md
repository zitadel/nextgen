# Agent Instructions — `apps/website`

The hosted cloud's front page at `/`, the platform's pages (`/platform/*`;
`/platform` itself redirects to the front page's section 02), its changelog
at `/changelog`, with a page
per entry and a feed under it, and the guide to choosing it or Zitadel v4 at
`/choose-version`.
Shared app rules: [`apps/AGENTS.md`](../AGENTS.md).

- The website says what Zitadel is and why; the docs say how. Never list
  commands to follow: link the feature's docs guide.
- The header is Platform ▾, Docs and Changelog (`app/nav.ts`), in the shape
  the agency gave zitadel.com's bar: few items, and a menu's panel hanging
  from the bar's left edge with its groups side by side, each a quiet
  heading over plain names. No Solutions menu, no second row and no row of
  six top-level items: the founder tried each and dropped it.
- The platform's pages are in four groups named for who they are about
  (`app/platform.ts`): Your users, Your customers, Your apps & agents, Your
  project. A group is a heading in the menu, never a page: the founder found
  an overview beside its features redundant ("Login" over "Embedded
  login"). Addresses are flat, `/platform/<slug>`, so a page can change
  groups without moving.
- Place a page by who is signing in, never by protocol. So OpenID Connect
  has a job in three groups; a customer's directory pushing people to you
  (SCIM) is Your customers, you pushing people to other apps is Your apps &
  agents; roles for your colleagues are Your project.
- Under Your apps & agents, "agents" are the ones you build into your
  product, as Agent identity's page says; everywhere else "your agent" runs
  Zitadel for you.
- A page's `name` is its one name in the menu, section 02, its page, the
  footer and `/llms.txt`. Search words go only in its `metaTitle` and
  `description`.
- A feature that is not built keeps its place with `status: "planned"`: a
  quiet Planned tag (`PlannedTag`, `app/sections.tsx`) beside its name, and
  "(planned)" in `/llms.txt`. Claim nothing else for it.
- Claim only what ships today; check `apps/cli`, the OpenAPI source and
  `apps/docs`. Shared copy (`app/message.ts`, `commands.ts`' `agentAsks`,
  section 02's heading) names no planned feature.
- The front page says your agent can do the auth work and shows how, in
  this order and nothing else: the hero (on the left only "The open-source
  auth platform", the title, one line, the ways to start and an existing-project connection link; on the right the start window, your
  agent's tab first with its ask typing through the asks, and the frameworks
  setup scaffolds at its foot, from `app/frameworks.ts`, never floating over
  the fan), How it works (three
  moments as stills side by side, `app/stories.tsx`, each linking its
  feature's page), What you get ("Auth for your users, your customers and
  your apps.", as the boxes under it are named; the whole platform at a
  glance, a box per group, `app/capabilities.tsx`, and the way to Choose
  a version's table), You stay in charge (a recorded change as its diff
  beside the deployment history that lists it, then Review, Audit and Roll
  back, each over its command, and quiet links to Releases and Events),
  and a closing band with the ways to start, Talk to us, and one line on who
  it fits today that links Choose a version. No questions: `/llms.txt`
  answers those. No licence names: the footer's Licensing link has them. No
  line of what shipped last: the header's Changelog menu shows the newest
  entries on every page, and the founder found the line lost between the
  sections.
- Keep the hero's promise static; let only the start window cycle through
  concrete asks from `app/commands.ts`.
- Use the hero to name outcomes; explain the CLI and MCP connection in
  How it works, with connection instructions in the docs.
- A front-page section opens on a bold statement (`Part`, `app/sections.tsx`),
  a step under the hero's title; the diff is the page's one picture of a
  file in your repo.
- Nothing on the front page below the hero types, plays or hides behind a
  tab: the founder found the looping stories noisy and the tabs hid most
  features. A moment in How it works reads top to bottom in three parts and
  no more: the moment as the heading over its frame; in the frame the ask,
  plain, over what came of it, drawn from its recorded run; and under the
  frame its feature's page. No box around the ask, no commands under it and
  no sentence retelling the picture: the founder found the tiles crowded
  and the text under them too much.
- Lead the support picture with a finding and a suggested next step, then
  recorded evidence; never infer missing credentials from failed checks.
- The second moment's picture is the first's login again, whole, with the
  customer's button under its action and no ring: the founder found a
  ringed close-up of the button out of place. The three cards are one width
  and start on one line.
- A story (`Story`, `app/stories.tsx`) leads a feature page on
  `FeatureStoryPage`: the moment as its heading, a strip that types the ask
  and ticks in what your agent ran (`app/agent-story.tsx`), played once, with
  what the run printed in a fold. A change with no command shows its ask and
  names its file on a quiet line.
- A story's picture is drawn from its run (`app/stories.tsx`,
  `app/feature-pictures.tsx`), never lines typed in.
- A still that shows more than a run printed, such as Social login's filled
  fields, is worked out only by documented rules in a pure, spec-tested
  function (`app/showcase/`).
- A story shows a recorded run (`app/showcase/runs.ts`; Dana's sign-ins as
  `danaSignInsRun`), and its result says only what that run shows.
- Show a figure only where it was measured, with the measurement beside it.
- The ways to start (`app/cta.tsx`) are two buttons, Start in our cloud and
  Copy prompt for your agent, and quiet links; never more than three buttons
  in a row. Run it yourself opens the docs' quickstart.
- The header ends in Sign in, a quiet link to the console's sign-in, and
  Get started, the cloud's sign-up: most people expect an account first,
  and the console's first screen offers the agent's prompt and the CLI.
  Under the console's sign-in and sign-up, a line points Zitadel v4
  customers to v4's own sign-in (`apps/cloud-console`'s `SignInNote`).
- `launch-redirects.ts` maps every address today's zitadel.com serves to its
  place at launch: the same page, a redirect, or Zitadel v4's portal
  (`/login`, `/register`, `/admin`), which the domain's routing must send to
  v4 before this website answers. Wire an entry into `next.config.ts` once it
  is decided.
- A Planned page ends, over its closing, in Tell us you need it
  (`FeatureRequest`, `app/cta.tsx`): what people ask for decides what ships
  next. It names no date: new features ship fast, and visitors can start
  building today. Where Zitadel v4 has the feature today, it adds the way
  there (`V4Links`: start with Zitadel v4, or compare the versions).
- `/zitadel-v4` is the page for Zitadel v4 customers: where they sign in,
  their docs, that their setup keeps working, and how to try the new Zitadel.
  It says only what is true on launch day. Choose a version, this page, the
  footer's Zitadel v4 column and a planned feature v4 has today are the only
  places that link v4's sign-in and registration. The header has no Zitadel
  v4 link.
- Send existing-project visitors to `links.connectAgent`; the Events page's
  closing offers that connection instead of the app-setup prompt.
- What Zitadel Next is lives in `app/message.ts` as `SENTENCE`: the share
  image, `/llms.txt`, the closing band and the first question's answer, not
  the hero's lines. Render it from there, never as a copy.
- The front page's meta description, for search and shares, is
  `DESCRIPTION` beside it (`app/layout.tsx`), not the sentence.
- The front page's JSON-LD is `app/structured-data.tsx`, built from
  `message.ts`, `links.ts` and the CLI's and server's `package.json`; never
  add offers or ratings.
- The questions about Zitadel Next as a whole live in `app/message.ts`, word
  for word; the feature pages keep their own.
- A code window a feature page shows lives in `app/hoods.tsx`, never in the
  page: Next refuses extra exports from a `page.tsx`.
- Keep logos, badges and star counts off the pages; roadmaps belong on the
  docs and zitadel.com. That covers certification marks: the founder tried
  them in the footer and took them out, since nobody reads them at that
  size. The footer's Legal column links Zitadel's trust center
  (`links.trust`), which says who vouches for Zitadel; no page gets a trust
  section.
- A feature page uses a template in `app/feature-story.tsx`, its content in
  its own `page.tsx`. Every page has the same core: its title block, and at
  the end a closing band (the ways to start, its docs guide, and the two
  related features on one quiet line).
- A page's title block (`TitleBlock`, `app/sections.tsx`) is one heading on
  the page's left edge: its name, as the menu has it, over its claim, in one
  face. No label over it and no line under it; a claim never repeats the name.
- Give a block two kinds of text at most, a heading and one sentence: no
  mono label or number over a heading, and no tag that says what the block
  already shows. The founder found three kinds in one block too many.
- A built feature's page is `FeatureFrame` with `wide`, told in a few bold
  statements, most starting with "You": what the customer controls. Each has
  one sentence and still pictures, read from its recordings; only what works
  now. Start from the points the founder gave for the page.
- Nothing on a feature page is to be operated: the founder found
  interactive pictures too noisy. Stills are in `app/stills.tsx`.
- The founder found the feature pages bland and repetitive when every
  section was a statement beside a small free picture, or three text
  columns. So within a page no two neighbouring sections share a layout: a
  picture stands in a panel (`SplitSection`; `bare` only for a window),
  some sections sit on a band (`band`), and points are set as columns, rows
  or cards (`Points`' `as`).
- Vary the layout from page to page with `app/feature-sections.tsx`: a
  hairline grid of tiles with captions, a picture beside its statement, a
  band of the brand's light (one a page), points with no picture, a table.
- A built feature's page names nothing planned and has no Coming next: the
  founder removed it. A caveat the page would be false without is a point
  in its text.
- The site is written for the release it goes out with: what the founder
  says ships by then is shown without a disclaimer (sign-in through the
  OAuth & OIDC server, webhooks for events, one-time codes). Note beside
  the code where the claim rests on the founder's word.
- The OAuth & OIDC server's page names both protocols, so nobody has to
  guess that Zitadel is the OpenID Connect provider for your other apps;
  its address keeps the slug `oauth-server`.
- Agent identity, mostly unbuilt, keeps the Planned tag and says what works
  today (an agent as an app with its own client), then, in the future
  tense, what it will add: the founder asked for more than one story there.
- Every other part is optional and shows only where it passes its test:
  - Under the hood: one artifact that proves the story's claim, such as the
    files a command writes; never an API call or a schema's description.
  - Coming next: only where a page partly ships, at most three lines from
    the founder or `app/choose-version/features.ts`' roadmap.
- Never add a list of points (What you get) or Questions to a feature page:
  the founder found them confusing. A caveat the page would be false
  without goes in the story's result or Coming next.
- A planned feature's page (SCIM) carries the Planned tag and explains, in
  the future tense, how the feature will work, from its design note; then
  one line on what works in its place today. No ways to start.
- A feature page points to Zitadel v4 only while the feature is Planned and
  v4 has it today (`inV4` in platform.ts): the In v4 tag beside Planned, and
  one line under the title and in the request block. A built feature's page
  never does. This replaces the founder's earlier rule that no feature page
  points to v4, and needs his agreement before it merges. Choose a version is
  the one page that compares versions. Leave Google
  Cloud Spanner out of the copy for now.
- A customer's own provider coming into your app is Enterprise SSO, since
  "single sign-on" alone also means Zitadel as the provider (the OAuth
  server's page). Who of your colleagues may change the project is Project
  access, not Permissions, which reads as roles for your app's users.
- Self-hosting says where Zitadel runs: your machine, your servers with
  PostgreSQL, or Zitadel Cloud.
- Optional parts carry a small label, not a large heading.
- Break a code window's objects and arrays, never a value, so its lines fit
  the window at 1440px (`app/hoods.tsx` says how far).
- Each page gets a picture and a layout made for its own idea, never
  another page's with new words: the founder called one page in another's
  design cheap. Multi-tenancy is structure, so it opens on a map of nodes
  and lines (`app/platform-map.tsx`) with a row per layer. Sign-in methods
  is a choice, so it opens on three cards of one size side by side, each a
  drawing over a method's name, what it is and who it fits.
- Sign-in methods is about choice: you pick the methods that fit your
  users, one or several (the founder's narrative; its title is "Choose how
  your users sign in."). The choices are passkeys (with the device's
  fingerprint, face or PIN), username and password (the founder: "email is
  just a form of username"), and one-time codes, drawn as dashed slots with
  no Planned tag: the founder took the tag off, since the work is under
  way. Then mixing them for each kind of user: few sections, each
  full. The CLI refusing to switch off the last method is an admin's matter
  and stays off the page, and the rules are the Policies page's.
- Policies says how a policy works and what one can decide: the founder
  asked for the page when the rules sat at the foot of Sign-in methods, and
  found a first version that opened on a config file confusing. It opens
  on the mechanism, a check on a line (what is asked, your policy, the
  decision), drawn from the recorded cases; then a card per operation with
  what it decides (two ship: the password policy and the sign-up policy,
  `apps/docs` concepts/policies); then testing a rule, the cases beside the
  recorded `policy test` passing and failing; then how a rule ships. A
  session's length is no policy: one line says so.
- The founder found numbered boxes inside boxes impossible to read, and a
  tag on a line confusing: a map is names and lines, and a line carries
  nothing.
- On a map, draw only what ships, and the next thing of the same kind
  dashed (a next customer's team). Name what is unbuilt once, in a "Not yet"
  point or line beside what it belongs to, only from the roadmap
  (`app/choose-version/features.ts`) or the founder's word, noted beside the
  data, its sentence saying what exists today.
- Add a page for something unbuilt only with `status: "planned"`; the
  groups already say where each future feature goes.
- Say "team", never "organization" ([glossary](../../docs/design/glossary.md)
  §9–10), except in the Multi-tenancy page's title tag, where people search
  for it.
- "Sign-in" is what a user does; "login" is the component (`<zitadel-login>`,
  embedded login).
- Never put "agent-native" directly before "auth" or "identity".
- The header's links and menus of groups come from `app/nav.ts`: add a menu,
  a group or a link there, never in `site-header.tsx`.
- The footer's menu columns, the sitemap and `/llms.txt` read the same data.
- A removed page redirects permanently in `next.config.ts`' `redirects()`.
- It ports `zitadel/new-website`'s narrative redesign
  (`docs/narrative-ia-proposal.md` on that repo's
  `claude/zitadel-narrative-redesign-377a49` branch) and follows that repo's
  `apps/website` (Next.js App Router, Tailwind 4, its `packages/theme`), so
  components move over unchanged. Keep the website's names in
  `app/globals.css` (`bg-background`, `text-foreground`, `text-accent`).
- It does not use `@zitadel/design-tokens`; only the login previews paint with
  them, on the login's own atoms.

## Content-Security-Policy

- `csp-adapter.mjs` enforces each prerendered page's script hashes, and the
  404's for other URLs in place of `next.config.ts`' scriptless fallback.
- Never give a page a nonce or `'unsafe-inline'`: pages, the changelog too,
  stay prerendered ([why](../../docs/design/cloud/csp-docs-and-website.md)).
- `csp-adapter.mjs` copies `apps/docs/csp-adapter.mjs` but for the policy:
  change both.
- Load nothing from another origin without widening the enforced policy
  in the same change.
- The cloud's deployment checks (`e2e/console/src-deployment/routes.spec.ts`)
  fail a page with an unhashed inline script.

## The fonts

- Load every face through `next/font/local` from `app/fonts/`, never
  `next/font/google`: its build-time download has failed builds.
- Each file is the latin subset Google Fonts serves `next/font/google`, byte
  for byte. Keep each SIL OFL license (`*-OFL.txt`) beside its file. APK
  Futural is licensed, not open.
- To update one, take the file under `/* latin */` from the stylesheet served
  to `next/font/google`'s user agent (Azeret Mono's family is
  `Azeret+Mono:wght@500`):

  ```sh
  curl -A 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/104.0.0.0 Safari/537.36' \
    'https://fonts.googleapis.com/css2?family=Arimo:wght@400..700&display=swap'
  ```

- `apps/docs/app/fonts/` holds the same Arimo file; update both.

## The theme

- Dark and light share one set of names in `app/globals.css`: add a color as
  a token with a value on both sides, never a `white`/`black` literal.
- Build from the site's own pieces (windows, command blocks, the steps' labels
  and hairlines, the display title) and the brand's graphic pieces, never a
  color per section or phase.
- The brand's pieces are its gradient shapes (the hero's blade fan, the
  dividers'), orange light falling to black or the paper, the noise grain
  and the notched cards: components and assets in `app/brand/`.
- Their classes and tokens are `app/globals.css`' brand block and the
  `--color-brand*`, `--color-notch-*` and `--fan-*` tokens.
- At most one glowing element on any screen at 1440px: drop a glow rather
  than add one.
- Zitadel's orange is the only color for buttons, links and state; no brand
  color marks state, such as the current page.
- No colored card borders: the notched cards' hairline (`.notch-edge`) is the
  theme's neutral ink.
- The hero's fan is the agency's animation as an H.264 video over its first
  frame (`app/brand/hero-fan.tsx`), loaded from 1024px when idle, never for
  reduced motion or Save-Data. It beat the Lottie, an animated WebP and a
  WebM on size and looks.
- Keep the fan's first frame under 0.05 bits a pixel at 550×448, so the title
  stays the largest paint. Remake both from the agency's frames a shade darker
  (`lutrgb` minus 3), the video with `libx264 -crf 19 -tune animation`.
- Colour code where the page is built: JSON with Shiki and the docs' theme
  (`app/code.tsx`), a command's words in `app/command-line.tsx`; never ship a
  highlighter. The `--zl-shiki-*` tokens copy the docs': change both.
- `app/theme.ts` sets `data-theme` before the first paint, from the header
  toggle's choice or the system's; the login previews follow it.

## The logo and the favicons

- `app/logo.tsx` is the website's animated logo as inline SVG, its motion as
  CSS keyframes in `app/globals.css`. A hover plays it once to the end, and
  with `autoplay` it also plays now and then by itself (the header's and the
  footer's); never for reduced motion. Give each copy its own `id`.
- `apps/docs/components/logo.tsx` and `apps/console/src/app-shell/logo.tsx` are
  copies; change the copies together.
- `public/favicons/` and `public/favicon.ico` are the cloud's favicons: the docs
  link the same set, so a change here reaches them. `apps/console/public/favicons/`
  is a copy; change the copies together. A single `/favicon.ico` cannot replace
  the light/dark set.
- `layout.tsx` imports the share image (`app/og.jpg`) and sets no
  `metadataBase`: on Vercel, Next makes its URL absolute with the deployment's
  host. Render it from `scripts/og.html` at 1200×630 as a JPEG (quality 88),
  and change both when the footer's tagline, which it shows as its title,
  `app/message.ts`'s sentence or the quickstart's commands change.

## The commands and the recordings

- `app/commands.ts` holds every command, ask and prompt the site shows. Its
  `quickstart`, in the hero's terminal tab, follows the README's quick start;
  never add `--force`. When that journey changes, change the commands, and
  run them once against the published CLI.
- `/llms.txt` lists the files of a recorded session's setup
  (`app/showcase/sessions.ts`). Re-record rather than edit when what the CLI
  prints, the files setup writes or the flow format change.
- CLI output anywhere on the site comes from recorded runs
  (`app/showcase/runs.ts`): cut lines, never reword them; re-record rather
  than edit when the CLI's output changes.
- Record against a local server only (`start`, then `setup --framework next
  --server local` in a new app), on a terminal 100 columns wide with
  `NO_COLOR=1` and `ZITADEL_TELEMETRY_ENV=development`, with made-up names,
  IDs and secrets. Cut any link or secret the run prints.
- Each run's comment says when, how and with which CLI version it was
  recorded; text on a page that names a version names its run's.
- `login-preview.tsx` draws each login screen from `@zitadel/components`'
  atoms in the default template's English copy. When that copy or a step's
  fields change, change the screens.
- The previews' light-DOM chrome (`login-preview.module.css`) follows
  `packages/components/src/orchestrator/templates/layout-chrome.css`; follow
  its changes.
- The atoms load through one dynamic import once the first preview nears the
  viewport. `brand-tokens.ts` sets their `--zl-*` base layer from the
  package's `tokens` and `cssVars`, the light side from its `tokensCss`; JSX
  types are in `app/zl-elements.d.ts`.
- Every window is `app/window.tsx` and every command line
  `app/command-line.tsx`; colors come from the `@theme` in `app/globals.css`.
- Next resolves `@zitadel/components` to its `dist/`, so `build` and `dev`
  depend on `@zitadel/components#build`.

## The changelog

- An entry, `changelog/<slug>.md`, tells one notable change, which an agent
  drafts with `skills/zitadel-changelog-entries`. The GitHub Releases keep
  every change of each version; never list them all here.
- `app/changelog/entries.ts` reads the entries when the site builds, and finds
  the release that ships each one's pull requests in the published packages'
  `CHANGELOG.md`, which `build` lists as inputs in `turbo.json`. A broken
  entry fails the build.
- Render an entry's Markdown only through `app/changelog/markdown.tsx`, as
  elements and never as HTML: this origin also serves the console's session.
  The feed carries each entry's plain-text summary instead.
- Keep `metadata.internal` in the skill's `SKILL.md`: it keeps the skill out
  of the users' installs, `zitadel skills add` and
  `npx skills add zitadel/nextgen --full-depth`.

## The pricing page

- `/pricing` shows the cloud's price list, which `app/pricing/catalog.ts`
  reads from `apps/cloud-functions/src/pricing/catalog.json` when the site
  builds; never type a price into the page.
- The offer is three steps, Free, Add-ons and Enterprise: the cards
  (`app/pricing/plans.ts`) and the comparison's columns keep that order.
- Self-hosting is the same steps under the switch, never a section of its
  own; show a block for one deployment with `parts.tsx`' classes, no script.
- Enterprise is quoted, never listed: its cards say Custom and link
  `links.contact`, and its column says Custom wherever a price would stand.
- Give a new meter or line a group in `app/pricing/compare.ts`;
  `compare.spec.ts` fails while one sits in Other.
- Put an explanation in the page's questions, never under a price or a
  section's title.
- A feature's status comes from its Choose a version row, mapped in
  `app/pricing/status.ts`; `status.spec.ts` fails on a feature with none.
- Price only an add-on that works today, at least in part; one still to come
  goes under What's coming with no price until it is Coming next.
- Give the calculator a question for a meter in `app/pricing/estimate-inputs.ts`,
  never a price; `estimate.spec.ts` fails on a sellable meter with none.
- A field the page reads gets a type in `catalog.ts`; the specs run the
  page's formatting over the real file, so a reshaped catalog fails there.
- Zitadel is free for now: a notice over the cards says so before any
  price, and that the prices are where pricing is heading and may change.

## The plain pages

- Contact, About, Blog and Legal (`/legal`, a page per document in
  `app/legal/documents.ts`) share `app/simple-page.tsx`: the header, a
  heading and a lead, cards, and the footer.
- Content still to come is a `Placeholder`, a dashed box labelled so, never
  copy that reads as final. A legal page links its current text in v4's docs
  until the text moves here.
- The blog moves here from the v4 website at launch with every post at its
  address; until then `/blog` is a placeholder.
- The footer's Company column holds About, Blog, Careers, the help center and
  Talk to us; Legal holds the documents, Security, the trust center and
  Licensing.

## Analytics

- Send a custom event only through `app/analytics.ts`, and list it in
  [`docs/product-analytics-events.yaml`](../../docs/product-analytics-events.yaml) in the same change.

## Choose a version

- `app/choose-version/features.ts` holds every row, the guide above them
  (`CHOOSE`) and the date shown (`UPDATED`). Change all three when a feature
  ships or changes.

## Routing

The cloud routes every path no other service claims here (repo-root
[`vercel.json`](../../vercel.json)), so `app/not-found.tsx` answers what
nothing serves ([ADR 076](../../docs/adrs/076-error-pages-and-unmatched-routes.md) §4).

- A new page needs no rewrite, but must keep off the paths other services
  claim: `/api/`, `/console/`, `/docs`, `/cloud/`, `/schemas/v1/`, the
  server's root paths and the API's resource names (`vercel.json`).
- Load every other asset from `/_next/`: fonts through `next/font`, images as
  imports. Never use Next's metadata files (`app/icon.svg`, `opengraph-image`),
  which Next serves at the root.
- Link another app with a plain `<a>` (`app/links.ts`), never `next/link`.
- `/llms.txt` (`app/llms.txt/route.ts`) links paths on the same host.
- `/robots.txt` and `/sitemap.xml` (`app/crawlers.ts`) speak for the whole
  host; only production's build lets crawlers in. List a new page there.
- At launch this site answers zitadel.com, so it serves zitadel.com's
  `/.well-known/security.txt` itself (`app/.well-known/security.txt/route.ts`)
  and keeps zitadel.com's short addresses (`/chat`, `/trust`, `/careers`,
  `/vulnerability`) as redirects in `next.config.ts`. Move the file's
  Expires forward before it passes.

## Checks

```sh
turbo run typecheck lint test build --filter=@zitadel/website
turbo run start --filter=@zitadel/website   # the build on port 3004
```

Vercel runs `turbo run build --filter=@zitadel/website`; the build's key
holds the deployment's ID, so Vercel never restores it
([turborepo.md](../../docs/design/build/turborepo.md)).
