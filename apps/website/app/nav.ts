import { links } from "./links";
import { FEATURE_GROUPS, FEATURES, featurePath } from "./platform";

// The header's top level after the logo, left to right (site-header.tsx):
// each item a link, or a menu whose panel sets its groups side by side and
// whose groups a phone's menu lists one under another, each under its
// heading. The footer lists a menu's groups as columns (site-footer.tsx). A
// Pricing link is one more item here, and another group one more entry in a
// menu's groups: data, not layout.

/**
 * A page in a menu's group; `id` is the page's, which marks it as the current
 * one, and `planned` tags a feature not built yet.
 */
export type NavEntry = {
  label: string;
  href: string;
  id?: string;
  planned?: boolean;
  /** Prototype B: a planned feature Zitadel v4 has today. */
  inV4?: boolean;
};

/** A menu's group of pages under its heading. */
export type NavGroup = { heading: string; entries: readonly NavEntry[] };

/** A link, or a menu of groups. */
export type NavItem =
  | { kind: "link"; label: string; href: string; id?: string }
  | { kind: "menu"; label: string; groups: readonly NavGroup[] };

export const NAV: readonly NavItem[] = [
  {
    kind: "menu",
    label: "Platform",
    // The platform's groups (platform.ts), each named for who it is about.
    groups: FEATURE_GROUPS.map((group) => ({
      heading: group,
      entries: FEATURES.filter((feature) => feature.group === group).map(
        ({ slug, name, status, inV4 }) => ({
          label: name,
          href: featurePath(slug),
          id: slug,
          planned: status === "planned",
          inV4,
        }),
      ),
    })),
  },
  { kind: "link", label: "Pricing", href: links.pricing, id: "pricing" },
  { kind: "link", label: "Docs", href: links.docs },
  { kind: "link", label: "Changelog", href: links.changelog, id: "changelog" },
  // Prototype B, the full picture: Zitadel v4's customers get a door of their
  // own in the header, beside the new product's pages.
  { kind: "link", label: "Zitadel v4", href: links.forV4, id: "zitadel-v4" },
];
