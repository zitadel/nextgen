# Console ADR 0005: Team navigation

> **Status:** Accepted (§1 and §3, shipped with #1803); §2's sidebar is
> accepted and built (amended 2026-12-07, 2026-12-14); §4 is a recorded target, decided
> when accounts matter
> **Date:** 2026-10-21; accepted 2026-10-22; amended 2026-12-07, 2026-12-14
> **Implementation state:** §3 is implemented. §2's sidebar, way back, top bar
> and route are implemented, with Users and Team settings
> (`src/routes/_authed/teams/$teamId/`), and replace §1's tabs. §2's
> configuration entries wait for a team audience. §4 is open.
> **Scope:** `apps/console` only. See [`apps/console/AGENTS.md`](../../AGENTS.md).

## Context

The console has two layers of context. The **project** scopes every portal
screen: the top bar's project switcher selects it, and the sidebar lists what
can be done in it (Console ADR 0001 §4). A **team** is one level down, so
the question is whether opening a team is entering a scope or opening a
resource.

The two answers lead to different chrome:

- **Scope:** the sidebar swaps to the team's own nav and the top bar gains a
  second switcher. This is Vercel's model when you open a project.
- **Resource:** the sidebar stays on the project with Teams marked, and the
  team's sections are tabs on its detail page, as user detail's are.

Mixing them confuses people. A team switcher in the top bar with an unchanged
sidebar looks like a scope, but nothing outside the team page reads the team,
so people lose track of where they are.

Which model fits depends on what a team owns. On the API today:

| Section | API | Team's own? |
| --- | --- | --- |
| Team settings (name) | `GET/PATCH/DELETE /teams/{team_id}` | yes |
| Members | `POST /users/query` filtered on `team_id` | yes, via membership |
| Access | `/role_assignments` filtered on the team; team-scoped role assignments | yes |
| Login flows | `/flow_definitions` with `audience.team_ids` (app > team > project) | override, implemented |
| Branding | `/branding`, latest revision per project | no; the team audience is future work in root ADR 040 |
| IdPs | `/idps`, no audience | no |
| Operation policies | root ADR 066, Draft; the audience is #1264 | no |
| Domains | none | not modelled |

The only configuration a team can override is a login flow, and the console
has no screen for flow definitions yet.

## Decision

### 1. A team is a resource: tabs on its detail page

> **Superseded (2026-12-07) by §2**, which no longer waits for a team to own
> configuration. Kept for the reasoning.

Team detail keeps the project's sidebar, with Teams marked, and carries its
sections as tabs: Overview (the rename), then Users (the team's members by
the `team_id` filter, or the users it owns by `lifecycle_owner_team_id`, and
Add user). Access and Login flows join as tabs when they are built.
A refused member read costs the Users tab its list, not the page.

### 2. A team opens a list of its own

> **Amended (2026-12-07):** this section first waited for a team to own
> configuration (a team audience on branding or IdPs, or #1264 for policies).
> Since then a project's Settings and Events each swap the sidebar for a list
> of their own (D30, D40), which left a team's tabs the one screen with
> sections that did not, under a top bar that already showed a team switcher.
> The sidebar is built now, with the pages a team has; the configuration
> entries still wait for their team audience.

> **Amended (2026-12-14):** the team's list first sat under a heading that
> led back to Teams, and the team switcher listed the teams over an `Add team`
> action. The list holds the team's pages only, and the way back is the team
> switcher's `All teams`.

Opening a team swaps the sidebar for the team's list, following Vercel's
model:

- **Sidebar:** the team's pages: Users (the team's members by the `team_id`
  filter, or the users it owns by `lifecycle_owner_team_id`, and Add user),
  then Team settings (the rename). A team opened with no page named lands on
  Users. Members also adds an existing
  user of the project and removes a member; the server decides who may, and
  its refusal is shown. A refused member read costs the
  Users page its list, not the team its pages. Access, Login flows, Branding
  and IdPs join as pages when they are built, never as tabs. Each
  configuration entry lists the project's resources and the team's overrides
  of them; an override is a resource whose `audience.team_ids` names the team.
- **Way back:** the team switcher's `All teams` opens Teams, the list of
  them; the team's list has no heading row. The top bar's project
  switcher still leads to the project; from a team's page it opens the chosen
  project's Overview, since the team belongs to the one left behind.
- **Top bar:** `Project ▾ / Team ▾`, two real switchers, each a searchable
  list. The team's finds a team by name or id and shows the id under each
  name; beneath its rows are `All teams` and `New team`, which opens the Add
  team drawer and then the new team. Switching team keeps the current section.
- **Route:** the team id stays in the path (`/teams/$teamId/...`), so the
  view comes from the route, as the account list does (`app-shell.tsx`), and
  a team URL survives a refresh.

The tabs from §1 became the team list's first pages.

### 3. Accounts are not surfaced yet

> **Note (2026-10-29):** the hosted cloud now bills per team (root
> [ADR 084](../../../../docs/adrs/084-hosted-cloud-business-systems.md) §3,
> §6), so accounts matter, and §4 is due.

Beside Projects, the account sidebar holds one row of the console's own,
**Settings**, and its list one page of the console's own: **Profile**, the
person's profile (D29). The cloud does not use
accounts (teams in the platform project) for anything a person acts on, so
the console shows none: no account under the person's name, no list of
their teams, no account rename, and no account in search.

When accounts matter, they come back as §4 describes: an **Overview** listing
the person's accounts (`GET /users/me/teams`), each opening its settings,
and the account shown on every project.

### 4. Open: a person in more than one account

Not decided; recorded for the follow-up. An account is a team in the
platform project. The console today assumes the person has one:

- An account shown anywhere would be the first team on the person's roster
  (`GET /users/me/teams?limit=1`), which is alphabetical order, not a choice.
  That is one reason §3 shows none.
- The project switcher and search list every project the person holds a
  grant on (`GET /users/me/projects`), across all their accounts, in one
  list with no account shown.

So with two accounts, naming one account would contradict a project list
that mixes both. Making it consistent means showing the account on every project:

- **Top bar:** `Account ▾ / Project ▾ / Team ▾`. The account comes first and
  filters the project switcher and search; footer and account settings
  follow the selected account. The selection lives in the URL, like
  `?project=`.
- **Until an account is chosen:** projects grouped by account in the switcher.
  Projects with no owner sit under "No account".
- **Projects list and project settings:** an Account column or field.

It needs, first:

- **Backend:** the owning team on the project response (`owner_team_id`, with
  its name or an expand) and an `owner_team_id` filter on
  `GET /users/me/projects`. The owner is already recorded when a project is
  claimed (`GET /projects/{id}/claim/status` returns its `team_id`), but no
  project read exposes it.
- **Product decision (#333):** whether account membership grants access to
  the account's projects, or only grants do. That decides whether the
  switcher lists the account's projects or only the person's.

## Consequences

- The top bar's team switcher now stands for the scope the sidebar shows, and
  keeps the page when it switches team.
- The backend work that unlocks §2's configuration entries is a team audience on branding (root ADR
  040) and on IdPs, and #1264 for policies.

## Related work

- Console ADR 0001: routing and the route-driven sidebar views.
- Root ADR 024: team membership versus lifecycle ownership.
- Root ADR 040: branding revisions and the app → team → project ladder.
- Root ADR 066: operation policies, with the audience in #1264.
