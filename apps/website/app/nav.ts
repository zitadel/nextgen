import { links } from "./links";
import { CLASSIC, PRODUCT } from "./message";
import { FEATURE_GROUPS, FEATURES, featurePath } from "./platform";

// The header's top level after the logo, left to right (site-header.tsx):
// each item a link, or a menu whose panel sets its groups side by side and
// whose groups a phone's menu lists one under another, each under its
// heading. The footer lists a menu's groups as columns (site-footer.tsx).
// The two products come first, each under its own name as a plain link to
// its page: a real link with the product's name, for people and agents. Docs, Pricing and Sign in lead to this product; each of those
// pages has one quiet way to Classic's.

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

// The platform's groups (platform.ts), each named for who it is about,
// with its pages. The footer lists them as columns; /product shows them
// as boxes. The header no longer has a menu of them: a product's name is a
// plain link to its page, so people and agents reach it in one step.
export const PLATFORM_GROUPS: readonly NavGroup[] = FEATURE_GROUPS.map((group) => ({
  heading: group,
  entries: FEATURES.filter((feature) => feature.group === group).map(({ slug, name, status }) => ({
    label: name,
    href: featurePath(slug),
    id: slug,
    planned: status === "planned",
  })),
}));

export const NAV: readonly NavItem[] = [
  { kind: "link", label: PRODUCT, href: links.product, id: "product" },
  { kind: "link", label: CLASSIC, href: links.classic, id: "classic" },
  { kind: "link", label: "Docs", href: links.docs },
  { kind: "link", label: "Pricing", href: links.pricing, id: "pricing" },
  { kind: "link", label: "Changelog", href: links.changelog, id: "changelog" },
];
