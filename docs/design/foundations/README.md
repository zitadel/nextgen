# Visual foundations — theme refinement

**Status: PROPOSED — review required.** Scope: Console and Preview Docs, light and dark. Tracking: [#3697](https://github.com/zitadel/nextgen/issues/3697). This document is a review proposal, not an approved D-decision or evidence of implementation. [Design decisions](../decisions.md) remain authoritative; [Console UI patterns](../console/ui-patterns/README.md) retain their existing approved targets until explicitly amended. The website is a future consumer, not part of the current implementation scope. Agent-first experience/IA evolution is a separate later initiative.

## Design intent

One recognizable ZITADEL visual foundation across products, not identical layouts. Aim for restrained surface hierarchy, legible typography, quiet decoration, distinct interaction states and equal quality in both themes. Preserve navigation, routing, resource and form semantics, responsive widths, existing component tracks and the established 8px Console component-radius convention. Do not redesign the Console shell or force the Docs into an admin-dashboard layout.

## Ownership and technical architecture

The published Figma library is the visual token authority. Use the existing [design-token package and export workflow](../../../packages/design-tokens/AGENTS.md); do not hand-edit generated CSS, add app-local hex values for shared roles or fork the palette. Console uses the shadcn adapter; Docs uses Fumadocs' shadcn preset and maps the same `--zl-*` variables. Keep Fumadocs components and reading-specific geometry. Future website integration should map common roles without importing Console layout rules. Before changing shared token values, check Login/branding and every other consumer; preserve customer branding behavior and resolve any scope conflicts explicitly.

## Color and surfaces

The following are **candidate values for visual evaluation**, not implementation instructions. Test real screens before selecting final values. All values in the Current columns are generated code baseline.

| Semantic role | Current light | Current dark | Candidate light | Candidate dark |
| --- | --- | --- | --- | --- |
| background | #fafafa | #050505 | #ffffff | #141414 |
| sidebar | #fafafa | #171717 | #f5f5f5 | #1b1b1b |
| card | #ffffff | #121212 | #ffffff | #191919 |
| foreground | #0a0a0a | #fafafa | #171717 | #ededed |
| muted-foreground | #737373 | #a3a3a3 | #626262 | #a3a3a3 |
| border (decorative) | #e5e5e5 | #252525 | #e5e5e5 | #303030 |
| sidebar-accent | #f5f5f5 | #262626 | #e8e8e8 | #292929 |
| input / necessary control boundary | #e5e5e5 | #ffffff26 | #808080 | #777777 |
| ring (solid candidate) | verify current usage | #737373 | #737373 | #8a8a8a |

The Console currently uses `bg-background` for its sidebar; Docs uses the semantic sidebar surface. Evaluate using the sidebar role in both applications with a subtle edge and clear active state. Do not change navigation items, widths or behavior. Evaluate a flat, non-inset Docs reading canvas without the rounded outer content frame; keep search, table of contents, content width, code examples and all responsive behavior. A rounded card remains valid where it represents a contained component, not a universal page wrapper. Separate decorative outlines/dividers from boundaries necessary to identify interactive controls; do not globally brighten borders to solve form contrast. Distinguish elevation via small tonal steps, outlines or restrained shadows rather than stacking all three.

Candidate foreground/muted foreground and control-border values have been calculated using WCAG relative luminance on opaque flat surfaces. Minimum sampled ratios across the candidate canvas, sidebar, card and sidebar-accent surfaces: light foreground 14.63:1, muted 4.98:1, control 3.22:1, solid ring 3.87:1; dark foreground 12.43:1, muted 5.77:1, control 3.25:1, solid ring 4.21:1. These are not a product accessibility audit. Composited alpha, overlays, semantic/status colors, hover/active states and actual adjacent backgrounds need separate verification.

## Typography

Retain the established Arimo body and APK Futural display font as the starting point; APK Futural has a single regular weight. Verify real loaded font faces and weight, rendering, line height, letter spacing and contrast before changing font families or the Console type scale. Use existing named Console roles; reconcile Figma/code discrepancies rather than introduce per-screen text styles. Docs reading typography should be comfortable for long text (evaluate 16px body with roughly 1.6 line height and 65–80 characters per line); keep distinct article, section, inline-code and UI-label roles. Test display face for page titles and a restrained sans hierarchy for subordinate headings as a candidate, not a blanket conversion. Keep link affordance, semantic heading structure and code readability. Font smoothing is an opt-in browser experiment to compare, not a universal accessibility fix.

## Theme behavior

Existing Console supports Light/Dark/System, defaults to OS, persists in browser storage and applies data-theme before paint. Docs uses Fumadocs RootProvider with both class and data-theme. Proposed target: same preference semantics across Console and Docs; default System for new visitors; explicit Light or Dark overrides system changes, System reacts live; persist the preference (not the resolved color) across reloads, navigation and tabs. On the same origin, evaluate a shared storage contract with safe migration of existing preferences, storage-unavailable fallback and no first-paint theme flash. Keep data-theme, Fumadocs class and native color-scheme consistent. Verify actual implementation and storage keys before changing them; do not override customer-branded authentication surfaces.

## Accessibility and interaction

Target WCAG 2.2 AA: normal text 4.5:1; large text 3:1; visual information necessary to identify active controls and states 3:1 against adjacent colors (decorative edges and inactive controls are exempt); visible keyboard focus, not obscured. See [WCAG 2.2](https://www.w3.org/TR/WCAG22/) and [non-text contrast](https://www.w3.org/WAI/WCAG22/Understanding/non-text-contrast).

The Figma Team Users Add user audit recorded these findings; remeasure computed browser colors before closing them.

| Finding | Recorded dark-mode ratio | Required follow-up |
| --- | --- | --- |
| Input/InputGroup/Select border | 1.4:1 | Dedicated semantic control boundary, test actual adjacent colors >= 3:1 where necessary |
| Unselected radio | 1.4:1 | Same semantic boundary; selected and unselected distinguishable without color alone |
| Focus halo | 1.9:1 | Visible focus indicator; solid semantic ring candidate, test Button and all controls against adjacent colors |
| Read-only value rendered disabled | 2.7:1 | Separate read-only and disabled semantics; readable value >= 4.5:1 for normal text, no misleading editable/hover affordance, preserve focus/copy where appropriate |
| Sheet title | 8.1:1 | Hierarchy issue, not contrast failure; foreground and named title style |
| Radio option labels | — | Align form-label role and weight unless intentional |

Do not add a native readonly attribute to a select that does not support it; use an appropriate non-editable value representation with correct accessible labeling. Verify keyboard order, focus-visible, invalid, hover, selected, disabled, read-only, loading, status and link treatment on both themes. Do not rely on color alone for state. Keep existing form validation and interaction semantics.

## Decision and rollout gates

1. Compare actual Console resource list, detail, form sheet and Events plus Docs article, code example and API reference in light/dark at desktop and narrow widths. Inspect rendered fonts and computed tokens; compare alternatives before choosing.
2. Approve semantic palette, surface treatment, typography and theme preference contract. Record the decision in the active decisions log, explicitly amend conflicting D47/UI-03/UI-05/UI-07 provisions and update the conflicts register. Do not mark proposed values approved prematurely.
3. Update Figma library components and token modes; publish only after review. Use the existing token sync workflow and inspect downstream diffs.
4. Implement shared component accessibility corrections and app-specific adapters; keep technical baseline docs in sync with the implementation PR. Verify Login/branding consumers, avoid unrelated navigation or feature changes.
5. Test both themes, contrast, keyboard/focus, narrow/desktop layouts, long content, theme reload/system change/cross-app navigation and first paint. Document residual issues and QA evidence before closing #3697.

## References

- [Console CSS](../../../apps/console/src/styles.css), [sidebar implementation](../../../apps/console/src/components/ui/sidebar.tsx), [Console styling baseline](../../../apps/console/docs/styling.md), [theme implementation](../../../apps/console/src/theme.ts)
- [Docs CSS](../../../apps/docs/app/global.css), [Docs root layout](../../../apps/docs/app/layout.tsx), [Docs implementation conventions](../../../apps/docs/AGENTS.md)
- [Generated color baseline](../../../packages/design-tokens/src/generated/tokens.css), [token authority](../../../packages/design-tokens/AGENTS.md)
