# Console navigation

Functional product-design reference for customer-facing navigation in the NextGen Console. The design target is submitted for review in #2608; this document does not assert that the target is implemented. It describes durable behavior, not implementation, and applies to every feature that adds pages, contexts or entry points.

Status labels: **Confirmed** records an agreed design target; engineering review and implementation alignment are still required. **Deferred** is intentionally not built in the current scope. **Existing implementation / requirement** identifies rules already documented in the repository, pending reconciliation where necessary.

Visual reference: [Figma · Navigation overview](https://www.figma.com/design/4Y4xUxdqu86mB5sYfdkueL/?node-id=2194-29821)

## Principles

- **Confirmed.** Single-project-first. One project is the primary use case for cloud and self-hosted customers.
- **Confirmed.** Applications, Teams and Environments are managed inside a project.
- **Confirmed.** Navigation follows use cases, not the technical account › project › team hierarchy.
- **Confirmed.** The sidebar is contextual and shows the navigation of exactly one context.
- **Confirmed.** Keep the existing project/team top-bar pattern: the project switcher is shown in the project-scoped shell, and the team switcher is shown in the Team context. Account settings has no top bar; use Back to app. See Figma for the context-specific composition.
- **Confirmed.** Multi-project use stays possible through the project switcher.

## Contexts

| Context | Kind | Sidebar items |
|---|---|---|
| Project | Primary | Overview, Users, Teams, Applications, User schemas, Authentication, Login flows, Branding, Deployments, Events, Project settings |
| Project settings | Secondary | Back row, General, Members |
| Team | Primary | Users, Team settings (current release); Events is deferred |
| Events | Secondary | Back row, global search, view switcher, filters of the selected view |
| Account settings | Secondary | Back to app, Profile, Billing, Support |

- **Confirmed.** Project and team navigation never appear in the same sidebar.
- **Confirmed.** Team settings is a regular navigation item and page in the Team context. It does not open a context of its own.
- **Confirmed.** Each feature page belongs to one navigation context. Primary destinations appear in that context’s sidebar; detail pages retain the active item of their parent destination.

## Entry points

| Entry | Destination | Status |
|---|---|---|
| Login, user with one project | Project context, Overview | Confirmed |
| Claiming | The claimed project, even if other projects exist | Confirmed |
| Deep link | The linked context and page | Confirmed |
| Home / logo, any selected customer project | Overview of the current project | Confirmed |
| Login, user with several projects | Most recently used project that remains accessible in the current account; otherwise existing project picker | Confirmed |
| Login, user with no accessible projects | Preserve existing setup entry and no-project handling | Existing implementation |

- **Confirmed.** A valid explicit deep link or claim takes precedence over remembered project selection. Never select a project that is no longer accessible or belongs to a different account.

## Routing

- **Confirmed.** Accessible pages can be opened directly by link. A deep link, refresh or browser back/forward restores the matching context, content and active item. Preserve the existing session guard and authorization behavior.
- **Existing implementation.** Preserve the existing route and URL conventions for project scope, team scope and Events filters. See [Console ADR 0001](../../../apps/console/docs/adrs/0001-console-routing.md), [Console ADR 0005](../../../apps/console/docs/adrs/0005-team-navigation.md) and [Console AGENTS.md](../../../apps/console/AGENTS.md). Engineering must reconcile these with the new customer navigation before changing routing.

## Context transitions

| From | Trigger | To |
|---|---|---|
| Project | Project settings | Project settings, General |
| Project | Events | Events, Audit events by default |
| Project | Teams list, then a team | Team, Users |
| Team | Team switcher | Team context of the selected team; preserve the current section where valid |
| Team | Parent Project in top bar | Parent Project context, Overview |
| Project-scoped shell | Project switcher | Same valid project-level list in the selected project; otherwise its Overview |
| Project, Project settings, Team, Events | Account menu, Personal account | Account settings |

- **Confirmed.** Among sidebar navigation destinations, only Project settings and Events show a trailing drill-in ChevronRight.
- **Confirmed.** Opening a secondary context replaces the sidebar with that context.
- **Existing implementation.** Project settings opens General; Events defaults to Audit events when no explicit view is requested. Preserve both defaults. **Confirmed.** Entering a Team without an explicit destination opens Users; the former Overview becomes Team settings. The current implementation still opens Overview.
- **Confirmed.** Selecting another project clears any incompatible Team context. Clicking the parent Project exits Team context; no separate leave/deselect action is introduced.

## Back navigation

- **Confirmed.** Every secondary context provides a back row and returns to the context it was opened from. Use the back icon specified by the corresponding Figma component.
- **Confirmed.** Project settings returns to Project. Events returns to Project in the current release; when Team-level Events ships, it returns to the originating Project or Team context. Account settings returns to the context the user came from.
- **Confirmed.** Icon-only back rows in the collapsed sidebar have an accessible label.
- **Existing implementation.** When Project settings or Project Events is opened directly, the back row leads to the Project Overview. Preserve this fallback. **Confirmed.** For Account settings opened directly without an originating context, Back to app resolves the current accessible project or uses the login selection rules.

## Switchers and menus

**Project switcher** (top bar)

- **Confirmed.** Search, the projects the user can access, New project.
- **Confirmed.** Selecting a project switches directly. **Existing implementation.** A valid project-scoped list stays open on project change; project-specific detail pages and Team context fall back to the new project landing. Preserve this behavior.
- **Confirmed.** No "All projects" action in the current scope.
- **Confirmed.** New project keeps the existing creation flow.
- **Existing requirement.** Logo navigation must not replay the logo animation (PR #2351); the destination is now the current project’s Overview, including for multi-project customers.

**Team switcher** (top bar, Team context)

- **Confirmed.** Search, the teams of the current project, All teams (Teams list of the current project, exiting Team context), New team.
- **Existing requirement.** Both switchers preserve existing search, selected-state indicators, ID truncation, hover/focus states, keyboard/touch accessibility and permitted creation flows. Do not reintroduce visible resource section labels; use New project and New team with their plus icons.

**Account trigger, menu and switcher** (sidebar footer)

- **Confirmed.** The account trigger stays in the sidebar footer of Project, Project settings, Team and Events. Account settings has no footer.
- **Confirmed.** Account settings is a secondary context, not a primary entry point. Cloud and self-hosted customers both keep access to it.
- **Confirmed.** Menu: Personal account (opens profile in Account settings), Customer account (opens the account switcher), Billing, Support, Sign out.
- **Confirmed.** Account switcher: back row to the menu, search, number of accounts, check on the current account, scrolling list.
- **Confirmed.** Switching Customer Accounts clears the previous account’s project and team context and resolves an accessible destination using the entry rules within the selected account. Do not carry an incompatible selection or route into another account. The current main-branch account menu does not yet implement this switcher.

## Events

| View | Filters |
|---|---|
| Audit events | Timeline (select), Category (checkboxes: Auth, Session, Admin, Entity, Policy), Type (select) |
| Sign-ins | Timeline (select), Outcome (checkboxes: Signed in, Failed) |
| API requests | Timeline (select), Status (checkboxes: 2xx Succeeded, 3xx Redirected, 4xx Refused, 5xx Failed) |
| All | Timeline (select), Category (checkboxes), Type (existing selector) |

- **Confirmed.** The view switcher lists the four views with icon and description and marks the current view.
- **Confirmed.** Filters sit in the sidebar under the view switcher. Changing the view replaces the filters with those of the new view. The event list keeps the full content width.
- **Confirmed.** Collapsed shows the back row, global search icon and a view trigger with the icon of the current view. The trigger opens the same view menu. Filter controls are not displayed in the collapsed sidebar.
- **Existing implementation.** Preserve responsive access to Events views and filters: the content toolbar button displays the current view and active-filter count; it expands the sidebar on desktop and opens the sidebar sheet on mobile. Hide it when the desktop sidebar is expanded. Preserve the filter state on expand/collapse.
- **Confirmed.** When switching between Events views, preserve the selected timeline and reset all view-specific filters.
- **Confirmed.** Multiple values within a checkbox group use OR; compatible filter groups combine with AND. Preserve existing query constraints, including the mutually exclusive Category and Type selection behavior and Type-driven navigation to All when selecting a Type (distinct from explicitly switching views), as well as server-side filtering and bounded pagination (D30). Do not extend backend query semantics by inference.
- **Confirmed.** Preserve Category and Type in All alongside Timeline, including existing options and behavior. Align the visual reference with the implemented controls. Do not remove existing Events filtering or search capabilities as part of this navigation change.
- **Deferred.** Team-level Events is not part of the current release. The Team Events destination and its context remain part of the future navigation model.

## Search

- **Confirmed.** Global search remains available in the Events sidebar. Search is the second row of the sidebar in every context except Account settings. Collapsed shows it as an accessible icon button in the same row. Preserve existing global search behavior unless explicitly amended.

## Responsive behavior

| Width | Sidebar | Status |
|---|---|---|
| 2560, 1920, 1440, 1280, 1024 px | Expanded (256 px) | Confirmed by design |
| 768, 390 px | Collapsed (48 px) | Confirmed by design |
| 768–1023 px | Collapsed by default (48 px) | Confirmed target |

- **Confirmed.** On desktop widths the header toggle switches between Expanded and Collapsed.
- **Confirmed.** Shared navigation rows keep their order, vertical positions and header height in Expanded and Collapsed. Labels are replaced by icons where applicable. Events filter controls are an exception (not displayed in Collapsed).
- **Confirmed.** Account settings has no collapse toggle. Its Collapsed state is responsive only.
- **Existing implementation.** Below 768 px the sidebar uses a persistent icon rail and opens a sheet for full navigation. Preserve that interaction, including access to Events filters. The approved target rail width remains 48 px; the current implementation uses 56 px. Default to Expanded at 1024 px and above, Collapsed below 1024 px; retain the existing below-768 px sheet breakpoint and manual desktop toggle.

## Visibility and permissions

- **Confirmed.** The project switcher lists only projects the user can access.
- **Confirmed.** New project and New team appear where the user's permissions and resource scope allow.
- **Existing requirement.** Portal surfaces are based on effective permissions, not membership or console-only feature flags (see [Console ADR 0004](../../../apps/console/docs/adrs/0004-console-deployment-modes.md)).
- **Existing requirement.** Billing and Support remain subject to deployment-specific availability and effective permissions; hosted-cloud add-on surfaces are not universal self-hosted features. **Confirmed.** Hide destinations without effective read permission. Show Billing and Support only when available and authorized; preserve existing authorization and action-level permission checks. Navigation visibility is not a security boundary.

## Deferred

- **Customer Projects directory and multi-project browsing.** Archived for a later iteration, not removed permanently. Designs are kept in the archive. Direct switching between accessible projects remains available.
- **Internal platform/support and advanced B2B navigation.** Not redesigned by this customer-facing specification. Existing platform access must not be removed without a separate decision.
- **Team-level login flows.**
- **Team-level Events.** Not part of the current release; retain the future design reference.

## Implementation review

- The product defaults above are resolved for this handoff. Engineering should raise concrete constraints against the target, rather than reopen settled UX rules by default.
- Preserve existing project selection/setup fallback, event search and filtering capabilities, platform/operator access, and non-conflicting technical behavior. Reconcile the new multi-project default, account switching, Team landing, logo destination, Events view-switch persistence and responsive default with the implementation.
- Review the affected routing and team-navigation ADRs with Engineering; this documentation PR does not change either ADR.

## Existing implementation references

- [Project default selection](https://github.com/zitadel/nextgen/blob/main/apps/console/src/features/projects/project-scope.ts), [recent projects](https://github.com/zitadel/nextgen/blob/main/apps/console/src/features/projects/recent-projects.ts), [context switcher](https://github.com/zitadel/nextgen/blob/main/apps/console/src/app-shell/context-switcher.tsx).
- [Project settings entry](https://github.com/zitadel/nextgen/blob/main/apps/console/src/routes/_authed/project/index.tsx), [app shell back navigation](https://github.com/zitadel/nextgen/blob/main/apps/console/src/app-shell/app-shell.tsx).
- [Events filter access](https://github.com/zitadel/nextgen/blob/main/apps/console/src/features/events/components/events-toolbar.tsx), [Events filters](https://github.com/zitadel/nextgen/blob/main/apps/console/src/features/events/components/events-nav.tsx), [Events query model](https://github.com/zitadel/nextgen/blob/main/apps/console/src/features/events/model.ts), [mobile sidebar breakpoint](https://github.com/zitadel/nextgen/blob/main/apps/console/src/hooks/use-mobile.ts).
- Code inspected on main; this is not a live-preview regression test. The confirmed timeline-only persistence target differs from the current `withView` logic, which can retain other compatible filters; reconcile during implementation.

## References

- Figma: [Navigation overview](https://www.figma.com/design/4Y4xUxdqu86mB5sYfdkueL/?node-id=2194-29821) · [Contexts in screens](https://www.figma.com/design/4Y4xUxdqu86mB5sYfdkueL/?node-id=2192-23024) · [Events views](https://www.figma.com/design/4Y4xUxdqu86mB5sYfdkueL/?node-id=2193-27732) · [Menus and switchers](https://www.figma.com/design/4Y4xUxdqu86mB5sYfdkueL/?node-id=2193-29492)
- Components: [ZITADEL / Sidebar](https://www.figma.com/design/HToNyqKwShDmqVurU7Xbld/?node-id=28971-5411) · [ZITADEL / Project Switcher](https://www.figma.com/design/HToNyqKwShDmqVurU7Xbld/?node-id=29658-2429)
- Delivery: [issue #2608](https://github.com/zitadel/nextgen/issues/2608)
- Existing documentation to reconcile during implementation: [Design Decisions](../decisions.md) (D22, D27, D29, D30, D31, D35, D40, D42, D44), [Console ADR 0001](../../../apps/console/docs/adrs/0001-console-routing.md), [Console ADR 0005](../../../apps/console/docs/adrs/0005-team-navigation.md), and [Console AGENTS.md](../../../apps/console/AGENTS.md). This documentation PR identifies superseded customer-facing provisions while retaining historical records and valid platform-specific rules. Preserve existing API contracts, permission checks and routing behavior unless explicitly amended by this specification. Raise specific technical constraints affecting the approved UX during implementation review. Engineering must review the affected ADRs and reconcile implementation in the delivery PR. No ADR changes are proposed in this documentation PR.
