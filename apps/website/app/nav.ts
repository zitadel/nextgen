import { links } from "./links";

// The header's top level after the logo, left to right (site-header.tsx):
// each item a link, or a menu whose panel sets its groups side by side and
// whose groups a phone's menu lists one under another, each under its
// heading. The footer lists a menu's groups as columns (site-footer.tsx).
// The front page explains every part of Zitadel to a person, and the docs,
// /llms.txt and /pricing.md give an agent the details, so the header has no
// Platform menu (the founder, 2026-12-11): Docs, Pricing and Changelog.

/**
 * A page in a menu's group; `id` is the page's, which marks it as the current
 * one, and `planned` tags a feature not built yet.
 */
export type NavEntry = {
  label: string;
  href: string;
  id?: string;
  planned?: boolean;
};

/** A menu's group of pages under its heading. */
export type NavGroup = { heading: string; entries: readonly NavEntry[] };

/** A link, or a menu of groups. */
export type NavItem =
  | { kind: "link"; label: string; href: string; id?: string }
  | { kind: "menu"; label: string; groups: readonly NavGroup[] };

export const NAV: readonly NavItem[] = [
  { kind: "link", label: "Docs", href: links.docs },
  { kind: "link", label: "Pricing", href: links.pricing },
  { kind: "link", label: "Changelog", href: links.changelog, id: "changelog" },
];
