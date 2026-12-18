# UI-01 — Tables & Resource Lists

**Authority:** [D47](../../decisions.md) defines the approved reusable pattern target; [README](README.md) distinguishes approved targets from the implemented baseline.

## 1. Purpose & Scope

Canonical specification for **reusable table and resource-list anatomy, visual geometry, column sizing, row navigation, configurable-column controls, sticky row actions and responsive behavior**. It applies wherever the respective table variant is used. **Individual screen column sets, labels, data values, exact routes, toolbars and one-off UI defects belong in later screen-level polishing tickets, not here.**

Link appearance is owned by UI-02, ID typography by UI-03, state semantics by UI-06. Global Page Layout and Navigation are separate and deferred; see the central decisions register.

## 2. Anatomy

**EXISTING:** Compose the shared `Page`, `ResourceTitle` (action and optional filter slots), `ResourceHeaderRow`, `ResourceHeadCell`, `ResourceRow`, `ResourceEmptyRow` and `LoadMore` from `resource-list.tsx`. Reuse the shared cells and row-action slot rather than implementing parallel screen-specific table primitives.

**EXISTING — primary list action placement (historical D19):** The list’s primary Create/Add action stays in `ResourceTitle`’s `action` slot beside the page title at every supported breakpoint. Do not stretch it to full width, move it below the title, or substitute a new layout merely because filters wrap. Filters remain in their separate `filter` slot. This restates the existing Console list contract; it does not prescribe screen-specific button labels.

**PRESERVE baseline layout contracts from `styling.md`:** page gutter 24px at `lg` / 16px below, page top 20px at `lg` / 16px below, the list header flush with its table, title row 36px, table top gap 20px at `lg` / 16px below, body cell height **56px** and horizontal inset 24px. Header cells retain the existing **24px leading / 16px trailing** insets. Preserve existing screen toolbar composition; column widths follow section 5.

Resource identity cells should display meaningful, nonduplicated identity information; when an identifier has its own column, do not unnecessarily repeat it within the main identity cell. **The exact fields and columns of each screen are not defined here.**

## 3. Visual Rules

**APPROVED CHANGE:** The shared **resource-list table head** becomes **44px** high, with labels using `muted-foreground` rather than the current 56px / `foreground` baseline. Preserve the existing head-label display face **12/16 with 0.72px tracking**. Body rows remain **56px**. This does **not** change `PANEL_HEAD_CELL`, unrelated panel tables or `PAGE_TITLE_ROW`.

**APPROVED reusable icon eligibility:** Decorative primary-name icons are omitted from **configuration-reference directories**; meaningful resource-identity icons in **resource directories** remain, as do independently meaningful secondary-cell, navigation, status, header and action icons. Do not remove icons indiscriminately. For the existing resource-row icon role, preserve **16px Lucide / 1.5 stroke**, not a globally inferred 0.6 stroke. Specific directory applications are reviewed at screen level.

Standard values use `foreground`; genuinely absent values may use a muted `—`. IDs use the canonical UI-03 **12px monospace / middle truncation where constrained**, with full original Copy via UI-02. No misleading identifier-type decoration when the actual identity remains readable. A resource-name link is **not underlined on hover** (UI-02).

## 4. Interaction Rules

**APPROVED:** A resource row may open a primary detail destination only **where a real route exists**. Clicking noninteractive row space opens that destination. Independent links, Copy controls, menus, popovers, inputs and buttons act on themselves only; they must not activate the enclosing row. Preserve native anchor semantics, modified clicks, keyboard focus, selection and touch. Rows without a valid destination must not imply navigation.

**APPROVED — sticky row actions:** Every applicable table **already providing a three-dot row-action menu** retains a dedicated **right-pinned/sticky trailing action column**. It stays present and aligned even when all content fits, the table contains few rows/columns, or horizontal overflow has not yet appeared. Preserve existing action-column, sticky-edge, scroll and breakpoint behavior. **Do not add a row menu to a table that does not have meaningful actions solely to satisfy this rule.** Menu icon and control behavior belong to UI-02.

**EXISTING — cursor paging (historical D5, API ADR 027):** For lists that support incremental loading, keep the existing cursor-based `LoadMore` pattern rather than introducing numbered/offset pagination. Show `Load more` only while the API indicates a next page. Do not display a total result count unless an API explicitly provides a trustworthy count; a partially loaded page is not the entire collection. This does not mandate pagination controls on lists whose data fits or whose APIs do not expose paging.

**Configurable-columns variant (D48 for the Users table):** Where optional column configuration is provided, use a discoverable **text-labelled `Columns` control at the right of the table toolbar**, not an icon-only or right-click-only affordance. Existing mandatory columns remain available and individual optional selections must be operable without repeatedly reopening the control. This defines the variant's interaction, **not a mandate to add column configuration to every table**. Available attributes, duplicates, permission filtering and persistence must be verified against the implementation.

## 5. Variants & Exceptions

**APPROVED — column sizing (all Console tables):** This is the only place these rules are kept; `styling.md` records how the code applies them.

- **Table width:** a table fills the width of its page layout (Default, Narrow or Full width), not the viewport.
- **Flexible columns** fill the remaining width, with a minimum set by their content. They need not grow equally: width follows content, hierarchy and usability. The **identifying column** (name, user, member) stays the widest.
- **Fixed columns:** Status and row actions are always fixed, and the row-action column is as wide as its menu cell. Data columns with short, predictable content (IDs, dates, roles, badges) may be fixed when that width fits.
- **Alignment:** a column's header and body share their width and their start. Long values truncate with an ellipsis; UI-03 owns how IDs are cut.
- **Narrow layouts:** columns keep their widths and never shrink below their minimum; the table scrolls horizontally inside its card.
- **No widths per breakpoint.** Pixel widths in a design frame are a visual reference for that one viewport.

Preserve the sticky start/end columns and the Users table's pinned columns (D23, as amended by D48). Panel-table headers remain distinct from the 44px resource-list header.

Table variants differ in their data, filters, optional columns, icons and valid detail destinations. Their **concrete column names/counts, resource-specific actions, routing targets, helper copy and screen-level exceptions are outside this reusable pattern specification**. Preserve existing product behavior unless a reviewed screen-level ticket authorizes a change.

## 6. States & Responsive Behavior

Differentiate initial loading, true zero data, filtered/no-results, fetch error and missing cell values; UI-06 owns their meanings and feedback. Do not render an empty state before loading resolves. Preserve accessible hover/focus/touch semantics and existing horizontal scrolling. Verify that the right-pinned action column stays fixed **both with and without overflow** and does not obscure data. Do not squeeze columns to make a particular screenshot fit.

## 7. Design & Implementation References

**Technical:** [`styling.md`](../../../../apps/console/docs/styling.md), [`resource-list.tsx`](../../../../apps/console/src/components/resource-list.tsx). **Design System:** `Table/Cell`, `Table/Head`. These component references do not authorize altering screen-specific column sets or sizes. Individual screen references belong to internal screen reviews/tickets rather than this pattern.

## 8. Verification Criteria

- [ ] The primary Create/Add action remains beside the list title at every breakpoint; filters may wrap independently without relocating the action (D19).
- [ ] Cursor-backed lists preserve `LoadMore` with no fabricated page numbers or total counts; the control tracks the actual next-page response (D5).
- [ ] Change only the **resource-list** header from 56px/`foreground` to **44px/`muted-foreground`**; retain 56px body rows, existing insets, typography and unrelated panel heads.
- [ ] Each table fills its page layout; the identifying column is the widest, and Status and row actions are fixed (section 5).
- [ ] Header labels start where the body content of their column starts.
- [ ] At narrow widths columns keep their minimum and the table scrolls inside its card; sticky and pinned columns behave as before (D23).
- [ ] Every existing row-action menu stays in the **right-pinned column**, including when no overflow is visible; no new menus are fabricated.
- [ ] Navigable rows require valid destinations; nested controls, real links, Copy, selection, keyboard, modifier keys and touch remain independent and accessible.
- [ ] Configuration-directory icon treatment differs from meaningful resource icons; existing 16px/1.5-stroke role and secondary icons preserved.
- [ ] Configurable-column tables expose the labelled toolbar control where that feature is applicable; schema/API/permission details reviewed with engineering.
- [ ] No screen-specific column list, route decision, CLI footer or helper copy is asserted by this shared specification; later polishing tickets cover those separately.
