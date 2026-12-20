# Console styling

How we style the console. Read this before adding a component or a CSS rule.

## TL;DR

- **shadcn/ui is the component library.** Install from the registry into
  `src/components/ui/` (`components.json`). Prefer a real shadcn component over
  hand-rolled markup whenever the Figma design system documents one
  (`ui.shadcn.com` links on every library node).
- **Design tokens are the colour/type/shape source of truth.**
  `@zitadel/design-tokens/css/shadcn.css` maps standard shadcn utility names
  (`bg-background`, `text-muted-foreground`, `rounded-md`, `font-serif`) onto
  `--zl-*` variables. Author against those unprefixed names — components
  re-theme for free via `data-theme` on `<html>`.
- **Tailwind is the convenience layer**, not a parallel design system.
- `src/styles.css` holds only the Tailwind entry, the token/shadcn imports,
  fonts, and global page theming. It must not grow component-scoped class rules.

## Which styling approach do I use?

```
Where does the component live?
├── apps/console/**  (shell, pages, layout, app widgets)
│     → shadcn components + Tailwind utilities (bg-background, …).
│       Do NOT author a bespoke CSS file or add rules to styles.css.
│
└── packages/components  (the Lit <zl-*> atoms for the login surface)
      → vanilla CSS in the atom's own zl-<atom>.css, keyed to --zl-* variables.
        Tailwind and shadcn components do not cross the shadow boundary, and
        the console never composes these (ADR 055).
```

## Token contract

| Layer | What you write | Resolves to |
| --- | --- | --- |
| Utility | `bg-background`, `text-card-foreground` | `--color-*` from `@theme inline` in `shadcn.css` |
| CSS var | `--zl-background`, `--zl-card` | Generated from `figma-export/` (dark `:root`, light `[data-theme="light"]`) |

Do **not** hardcode hex values. Do **not** reintroduce the retired console
semantic names (`bg-zl-surface-base`, `text-zl-text-primary`, …).

Light canvas is `#fafafa` (`background`); elevated surfaces (`card`, `popover`)
are `#ffffff`. Dark canvas is `#050505`; cards are `#121212`.

Corners are `rounded-md` (8px) on every console surface: cards, tables, panels,
dialogs, drawers, alerts and tab strips (D18). Do not reach for `rounded-lg`,
`rounded-xl` or `rounded-2xl`; the shadcn defaults that ship with them are
overridden in `src/components/ui/`.

## Component resolution (design → code)

**Inventory before building.** List every component a design uses and find where
each one comes from, before writing markup. Skipping this is how you end up with
several hand-rolled copies of a component the library already defines.

Work from the design's **component names**, not from what the screenshot looks
like — the names are the component identities. Map the full screen frame
(sidebar + main), not a content crop.

Resolve each name to a source, in this order:

1. Already in `src/components/ui/`? Use it.
2. In the shadcn registry? **Check before writing anything.** `combobox`, `field`,
   `input-group`, `alert` and `command` all exist.
3. Neither? Add it to `src/components/ui/` — once, shared. Never inline a
   library component inside a feature file.

**Mind which shadcn track a registry item belongs to.** `components.json` pins
`"style": "new-york"`, so the reference is `registry/new-york-v4/**` (Radix). The
registry also ships a newer track built on `@base-ui/react`, and the CLI will
install it without comment — pulling a second headless library alongside the
Radix components already here. `Combobox` is exactly this case: for `new-york` it
is the documented `Popover` + `Command` composition, which is what
`src/components/ui/combobox.tsx` implements. Adopting the Base UI track is a
deliberate, separate decision, not a side effect of a ticket.

### Specs come from the design system, not from screen mocks

Read geometry from the design-system library, not from a component instance placed
on a screen mock. Mock instances *are* library instances, so their resting
geometry is correct — which makes them convincing while hiding:

- the state matrix (hover, focus, **invalid**, disabled)
- size variants
- optional slots (leading icons, inline addons)
- appearance variants

Screen mocks are also not always internally consistent — the Add-user drawer wires
`Select`-shaped triggers to `Combobox` menus. Build from the component the design
*means*, and record which one you used.

`Select` = one option, no search. `Combobox` = searchable, with a single and a
multiple type. "Pick one, but searchable" is a Combobox — Radix `Select` offers
typeahead only, not filtering.

### Verify

Check computed values against the spec, not just a screenshot, and confirm both
themes and each breakpoint the design defines in a real browser. Leave dev
overlays visible for at least one click-through: the TanStack devtools badge sits
bottom-right, exactly where right-anchored sheets put their primary action.

Canonical examples:

| Region | Component |
| --- | --- |
| Nav chrome | `Sidebar` (`collapsible="icon"`): 256px extended, a 48px icon rail collapsed, 32px rows inset 8px in both. It starts extended from 1024px and as the rail below, until the person toggles it; under 768px the rail stays and the toggle opens the list as a sheet |
| Org/project picker | `Popover` + `Badge` |
| List filters | `ResourceFilter` (`src/components/resource-filter.tsx`), by the "List filters" recipe below |
| Users table | `Table`, `Avatar`, `Badge`, `DropdownMenu`, `Button`; `HoverCard` (identity), `Popover` (attributes) |
| Panel around a screen's content | `Card` |
| Attribute chip / CLI command in prose | `InlineCode` |
| How to change a panel from the CLI (a sentence, then the command with a copy button) | `CliHint` (`src/components/cli-hint.tsx`) |
| Any searchable picker | `Combobox` (`src/components/ui/combobox.tsx`) |
| Labelled form control | `Field` + `FieldLabel` (+ `FieldError` for invalid) |
| Create or edit drawer | `FormSheet` (`src/components/form-sheet.tsx`) |
| A form of a field or two, or a link shown once, in a dialog | `FormDialog` (`src/components/form-dialog.tsx`): Add origin, Invite member and the replacement invitation's link |
| Mutation error inside a form or card | `FormError` (`src/components/form-error.tsx`) |
| Field with a control inside its frame (a copy button under a message) | `InputGroup` (`src/components/ui/input-group.tsx`) |
| Button that is submitting | `Button` with `loading` |
| Row actions menu | `RowMenu` (`src/components/resource-list.tsx`), always the vertical ellipsis |
| Value to copy out: a command, a secret shown once | `CopyBlock` (`src/components/copy-block.tsx`) |
| Screen outside the app shell (sign-in, claim, server unavailable) | `StandaloneScreen` + `StandaloneMessage` (`src/components/standalone-screen.tsx`) |
| Centred state in place of a screen's content (the project picker) | `Empty` (`src/components/ui/empty.tsx`) |
| A directory or tab with nothing in it yet, where the design draws a card in place of its table; the docs link only where the design draws one | `ResourceEmpty` (`src/components/resource-empty.tsx`) |
| A table whose search or filter matches nothing, or a list whose design draws no first-use card | `ResourceEmptyRow` (`action` beside the message, `note` under it) |

### Status tones

A status pill's dot (`StatusBadge`, `StatusDot` in `src/components/status-badge.tsx`)
is coloured by what the status means, never per status. Add a new status to
`STATUS_TONE` there, under the tone whose meaning it has; an unlisted one reads
neutral.

| Tone | Token | Meaning | Statuses |
| --- | --- | --- | --- |
| `positive` | `success` | in force and working | `active`, `live` |
| `caution` | `warning` | held for now; someone can lift it | `suspended` |
| `critical` | `destructive` | on its way out, or gone, not coming back by itself | `pending_purge`, `expired` |
| `neutral` | `muted-foreground` | off, or not yet on | `deactivated`, `inactive`, `draft` |

A hard stop that is not one state among several (a revoked release) is the
tinted `destructive` `Badge` with no dot, not a tone.

Shared text styles (`PAGE_TITLE`, `SECTION_HEADING`, `SUBSECTION_HEADING`,
`OVERLINE`, `EYEBROW`, the panel table cells, `MONO_VALUE`, `SECONDARY_LINK`)
live in `src/components/typography.ts`.

- `MONO_VALUE`, 12/20 monospace: an identifier or value in a row or cell, such
  as a client ID or a variable's value.
- `SECONDARY_LINK`: a link to a referenced configuration (the schema a user is
  on). `muted-foreground` at rest, `foreground` on hover, never underlined. A
  primary name link is `RESOURCE_ROW_LINK`.
- A form label's `FieldOptionalIndicator` reads "(optional)".

- `SECTION_HEADING`, 16/20 (Figma `zitadel/section-heading`): every primary card
  and section title, the project page's Project details, Origins and Variables
  and Secrets cards included. `DetailSection` renders it as an `h2`; so do
  Field definitions, a login flow's User schema, Release content and the
  settings sections.
- `SUBSECTION_HEADING`, 14/20 (`zitadel/subsection-heading`): a subordinate heading
  inside a card body, such as an identity provider's Used by.
- The overline is for meta labels, table heads and drill-down breadcrumbs,
  never a section title.

The Figma style names are not the `heading-*` tokens in the exported
`4. Custom` collection, which are the larger marketing headings.

A mutation's pending and error state comes from `useSubmit`
(`src/hooks/use-submit.ts`), and cursor paging from `useLoadMore`
(`src/hooks/use-load-more.ts`) with the `LoadMore` button.

## Page wrapper — one top for every screen

Every console screen renders inside `Page` (`src/components/layout.tsx`): lists,
details, settings and System. It owns the page
gutter and, above all, the distance under the top bar, so no screen measures its
own. Do not add a per-screen wrapper with its own padding.

| Region | Value |
| --- | --- |
| Page top | 20px at `lg`, 16px below |
| Page gutter | 24px at `lg`, 16px below |
| Page width | `width`: `default` centres the content at up to 1120px (`--zl-container-page-default`); `narrow` at up to 704px (`--zl-container-settings`: Profile and the cloud's Billing, Support and Email); `full` takes the main area less the gutters (Users, Events). No screen sets a width of its own per breakpoint |
| Page bottom | 32px |
| Title row | 36px, title centred: `PAGE_TITLE_ROW` in `typography.ts`, used by lists, settings and System; a detail screen's `DetailHeader` has its own 24px title row |
| Fill | `fill`: at `lg`, exactly the height under the 56px top bar, as a column; the part that should take the rest uses `flex-1` with `min-h-0`, or with the least height it can show (Branding's card). Never a `100vh` offset |
| Beside a sheet | `besideSheet`: while a sheet that is not modal stands open (Events' event drawer), the page ends a gutter before it from `xl`; narrower, the sheet covers the page's right. Never let page content sit under an open non-modal sheet at `xl` |

## Resource list layout — one shell for every list screen

Every list frame draws the same shell: one page gutter, one cell padding, one
header label. The shared geometry lives in `src/components/resource-list.tsx` —
compose it rather than restating the numbers per screen.

Every list screen is a table on this shell, User schemas and Login flows
included (D17; the earlier card of rows broke on narrow widths). A screen
composes `Page`, `ResourceTitle` (with the Add button as its `action`,
beside the title at every width, D19, labelled with what it adds as the sheet
it opens is titled: `Add user`, `New project`, never a bare `Add`, the list's search as its `filter`,
beside the action on one 36px row and on its own row under the title on a
phone, where `filterBelow` keeps it at every width, as Events' search is, and
the list's `ResourceFilter` as its `below` row, by "List filters" below),
then `ResourceHeaderRow` +
`ResourceHeadCell`, `ResourceRow`, `ResourceEmptyRow` (a filter that matches
nothing; a directory or tab whose design draws a card when it has nothing yet takes `ResourceEmpty`) and `LoadMore`. A
fractional grid takes `RESOURCE_TABLE_FIXED`, which scrolls the table inside
its card below 576px rather than squeezing the cells. The card is a
`ResourceScrollCard`, which pins the row-menu column (`ResourceMenuHead` over
`ResourceMenuCell`) to its right edge.

| Region | Value |
| --- | --- |
| Page | `Page`: 24px gutter at `lg`, 16px below; the title and the table share its left edge; 20px top at `lg` |
| Title row | 36px with or without the Add button (`PAGE_TITLE_ROW`), as settings and System; detail screens use `DetailHeader` |
| Table top | 20px under the title row at `lg`, 16px below |
| Table head | `--resource-head` tall (44px comfortable, 40px compact), 24px leading / 16px trailing inset |
| Table cell | 56px tall, 24px inset, 8px block padding |
| Row density | `RESOURCE_DENSITY` on the table's card sets `--resource-head` and the body row height: `comfortable` (44px head, 56px rows, the default) or `compact` (40px head, 40px rows, 4px block padding, `RowMenu size="icon-xs"`; Events). Never restate a height per cell |
| Head label | display face, 12/16, 0.72px tracking, uppercase, `muted-foreground` |
| Row | `ResourceRow` takes the hover fill and pointer cursor only with `onOpen`; a row that opens nothing takes no hover fill. Every row tints while its menu is open |
| Row link | `RESOURCE_ROW_LINK`, `foreground`, medium weight, no underline on hover: the row's hover fill is the cue |
| Row menu | `RowMenu`, always the vertical ellipsis; `size` is `icon` or `icon-xs` |
| Row icon | 16px, stroke 1.5, `muted-foreground`, 10px to its label |

**Column widths** follow
[UI-01](../../../docs/design/console/ui-patterns/01-tables-and-resource-lists.md#5-variants--exceptions):

- `RESOURCE_COLUMN` fixes Status (160px) and dates (180px), an ID column is 200px
  and cuts its id in the middle (`ResourceIdCell`), and the menu column is as
  wide as its cell (`ResourceMenuHead`). A column that holds more or less than
  the badge or the date sets its own: an invitation's status with its reason, a
  request's status code, an event's time to the millisecond.
- The identifying column takes what the others leave: it has no width in a
  `RESOURCE_TABLE_FIXED` table, and is `RESOURCE_CELL_LEAD` in the others. What
  is left is the screen's, narrower than the identifying column.
- The Users table takes the properties a viewer pins, so it has no fixed grid,
  and bounds its width (D23): the unpinned attributes share one 280px Attributes
  column. A table wider than its card scrolls under its sticky row-menu column,
  and from 640px its sticky User column (`ResourceMenuCell`, and
  `RESOURCE_STICKY_START` with `ResourceScrollCard`).

The header block above the table is deliberately **not** shared: each frame
places its own toolbar, so the table's top margin stays with the screen.

Where a design reserves a trailing column for a row menu, keep the column even if
the menu is not built — dropping it re-spreads every other column and moves them
off the design's grid.

One value here looks like something it is not: the design's Lucide glyphs are
drawn at **stroke 1.5**, where `lucide-react` defaults to 2: a glyph at the
default weight reads heavier than the design even though its box measures
correctly.

### List filters

A list is narrowed through `ResourceFilter` (`src/components/resource-filter.tsx`):
**Add filter** lists the resource's properties, then the chosen property's
values by its type, and each set filter is a chip. The Users list
(`src/routes/_authed/users/index.tsx`) is the shipped example. To add it to a
list:

1. Describe the properties as `FilterDefinition`s (`src/lib/resource-filter.ts`)
   in `src/features/<resource>/filters.tsx`. A fixed set of values is
   `type: "options"`, a moment `type: "date"`; a status takes `statusOptions`
   (`status-badge.tsx`). A property that depends on another names it in the
   other's `clears` and says why it is `unavailable` until then.
2. Keep each value in the URL under its definition's `key`: accept only what
   the filter could have set in the route's `validateSearch`
   (`parseDateFilter` for a date), and leave the keys in `loaderDeps`.
3. Turn the values into the query's criteria in the feature, as `userFilter`
   (`src/features/users/list.ts`) does. The server narrows; nothing filters or
   counts the rows already loaded. A date's start is `dateFilterStart`.
4. Render it in `ResourceTitle`'s `below` row, merging each `onChange` patch
   into the search. The search field stays in `filter`.
5. In the empty state, tell "no match" from "none yet" with `isFiltered`, and
   clear with `clearedFilters`.

A new kind of value (a number, free text) is a new `type` in
`FilterDefinition` and its values list in the component, not a control beside
it.

## Resource detail layout — one shell for every detail screen

Resources (Users, Teams, Project settings) and configuration (Login flows,
Identity providers, Releases) draw the same detail screen: a header over body
cards of labelled rows. Compose `Page` + `DetailHeader` from
`src/components/detail-page.tsx`, then the body under `DETAIL_BODY`, its tab
row and cards 16px apart (`DETAIL_STACK`).

- A body card with a titled section is a `DetailSection`: the title, with an
  optional `aside` on the label rail (a user's schema and its
  `RevisionLink`) and `action` at the row's end, an optional
  `description` (a muted sentence about the whole section) under them, a
  rule, then the content. A card whose content is one framed surface (a
  login flow's diagram) turns the rule off (`rule={false}`). A single name field with its Save button is a
  `RenameCard` (`src/components/rename-card.tsx`).
- A labelled value is a `DetailRow`, its value in `DETAIL_VALUE`, and a card's
  rows sit in `DetailRows`. Do not lay out a label and value by hand: every
  card puts its values on the same 218px rail, and a label beside a form
  control takes `FIELD_LABEL_RAIL` (or `FIELD_GROUP_LABEL_RAIL` in a
  responsive `FieldGroup`) so the control starts there too.

- A row whose value is several items that each open to more (a release's
  pinned revisions, an application's clients) is a `DetailRow` with
  `align="control"` holding a `DetailAccordion` of `DetailAccordionItem`s
  (`src/components/detail-accordion.tsx`): a 24px title line, a 48px row
  pitch, and the opened content 16px under its title. A client's settings in
  that content are `DetailRows container dense`: 28px rows, 8px either side
  of the rule.

Settings (Profile) is a different composition: a bare title over one card of
labelled rows, in a centred column `--zl-container-settings` wide. Compose
`<Page width="narrow">` (`src/components/layout.tsx`), a `DETAIL_TITLE`
heading, then `SettingsCard`
(`src/components/settings-card.tsx`) holding `Field` rows: 24px inset, 20px
block, 16px between rows. No icon tile and no identity line: a settings screen
is not a resource with an id.

`DetailHeader` is the title row (a resource's icon tile, carrying the glyph of
its sidebar entry, the title, a status beside it) over one identity line: the `meta`
items, each value after its muted label, the id `copyable` and cut in the
middle, a rule between items. A `labelHidden` item (a user's email) stands
alone in the foreground. A screen whose list is not a sidebar entry (an
identity provider, listed in a tab of Authentication) takes a `parent` link to
that list, 8px over the title. The line stacks under `sm`. An `action` (a
release's menu) sits at the right, beside the title and the line together.

| Region        | Value                                                 |
| ------------- | ----------------------------------------------------- |
| Page          | `Page`: 24px gutter at `lg`, 16px below; 20px top at `lg`, as every screen |
| Header        | flush with the cards under it, no inset of its own     |
| Parent link   | 14/20 muted, 8px over the title row; only where the list is not in the sidebar |
| Title row     | 24px icon tile (`ICON_PLATE`) on a resource, 8px to a 24/24 display-face title, status 8px after |
| Identity line | 16px under the title row; 12/16, value 4px after its label, a 1px by 16px rule with 8px either side |
| Body          | 36px under the identity line; 16px between its parts   |
| Body card     | 24px inset, 20px block, 16px from title to rule to content; the 1px stroke is drawn inside the edge (`Card`'s inset outline), as the design draws it |
| Labelled row  | 218px label rail from `sm`, stacked below; 20px line, 4px block; 16px either side of a zero-height rule between rows |

Only resources (projects, teams, users, releases) carry the icon tile, the
glyph their sidebar entry carries at stroke 1.5; configuration (user schemas,
login flows, identity providers) has none. A value with no data behind it is
left out of the identity line rather than shown empty. Tabs are the body's
first element when a resource has more than one section (Users: Overview /
Authentication); a single-section resource renders its cards directly. A new
resource's detail screen composes this shell rather than measuring its own
frame.

## Traps that have already cost time

- **A registry default is not our design system.** `components/ui/*` arrives from
  the shadcn registry with the registry's own values, and where ours differ the
  fix belongs in that file, once — not re-applied per screen. `Input` is the
  recurring case: stock shadcn is `bg-transparent`, so a field takes on
  whatever surface it sits on. On the page that happens to look right; on a
  `Card` — every detail screen — it reads as the card and looks wrong. Our design
  fills an input with `background`, a surface of its own. If a control looks
  wrong on one screen and right on another, suspect an inherited surface and fix
  the component, not the screen.
- **A flex row will shave text by a pixel rather than wrap it.** A value in a
  `min-w-0` flex row shrinks below its natural width, and `truncate` then clips
  it. When the shortfall is smaller than an ellipsis glyph no ellipsis renders,
  so it reads as a missing character — a typo in an id, not truncation.
  Negative `tracking` makes the intrinsic width borderline enough for this to
  land on exactly one glyph. Identifiers get `shrink-0` and set their own
  container's width; the row wraps when there is no room.
- **Bare `border` is `currentColor`.** Tailwind v4 Preflight sets it, so a
  registry component writing `border-l` draws a near-white edge in dark mode. The
  base rule in `styles.css` points unqualified borders at the border token — and
  it **must** stay inside `@layer base`, or it out-ranks every `border-input` /
  `border-foreground/10` utility.
- **Variant specificity.** `Button`'s `has-[>svg]:px-3` out-specifies a plain
  `pl-*`/`pr-*`; use the `!` suffix or size the parent. When an override "won't
  take", suspect specificity, not a typo.
- **`asChild` needs prop forwarding.** `PopoverTrigger asChild` clones its child
  and injects `onClick`/ref/`data-state`. A custom trigger that does not spread
  rest props onto its root element is inert.
- **cmdk auto-highlights its first item** on mount, painting a filled row the
  design never shows. Gate the fill on real interaction.
- **Do not add a focus ring to an auto-focused input.** cmdk focuses the search
  field whenever the popover opens, so the ring would be permanently on — a state,
  not an affordance.
- **Error copy belongs to the API.** ADR 030 makes the payload's `message` the
  human-facing string; render it verbatim. Read it from the response **body** —
  `ApiError.message` is a transport string (`POST /users returned 409`). Where
  a frame words a refusal itself, map it by the payload's `code`.

## Theming (dark / light)

`data-theme` on `<html>` selects the token mode. Preference is `system` |
`light` | `dark` (`src/theme.ts`, toggle in the context bar). Prefer semantic
tokens over `dark:` utilities so surfaces re-theme automatically.

## Don't

- Don't hand-roll a pill/table/tab/sidebar that shadcn already provides.
- Don't paste CLI-generated HSL blocks into `styles.css` — the token pipeline
  owns colours.
- Don't import login atoms into console UI. The two surfaces share tokens, not
  components (ADR 055) — reach for the shadcn component instead, installing it
  from the registry if `src/components/ui/` doesn't have it yet.
