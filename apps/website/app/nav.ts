import { links } from "./links";
import { FEATURE_GROUPS, FEATURES, featurePath } from "./platform";
import { SOLUTIONS, solutionPath } from "./solutions";

// The header's top level after the logo, left to right (site-header.tsx):
// each item a link, or a menu whose panel sets its groups side by side and
// whose groups a phone's menu lists one under another, each under its
// heading. The footer lists each menu as a column (site-footer.tsx). A
// Pricing link is one more item here, and another group one more entry in a
// menu's groups: data, not layout.

/**
 * A page in a menu's group; `id` is the page's, which marks it as the current
 * one, and `planned` tags a feature not built yet.
 */
export type NavEntry = {
  label: string;
  href: string;
  line?: string;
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
  {
    kind: "menu",
    label: "Platform",
    groups: FEATURE_GROUPS.map((group) => ({
      heading: group,
      entries: FEATURES.filter((feature) => feature.group === group).map(
        ({ slug, name, title, status }) => ({
          label: name,
          href: featurePath(slug),
          line: title,
          id: slug,
          planned: status === "planned",
        }),
      ),
    })),
  },
  {
    kind: "menu",
    label: "Solutions",
    groups: [
      {
        heading: "Use cases",
        entries: SOLUTIONS.map(({ slug, name, line }) => ({
          label: name,
          href: solutionPath(slug),
          line,
          id: slug,
        })),
      },
    ],
  },
  { kind: "link", label: "Docs", href: links.docs },
  { kind: "link", label: "Changelog", href: links.changelog, id: "changelog" },
];

/** The header's plain links on the right, before its one primary button. */
export const NAV_END: readonly Extract<NavItem, { kind: "link" }>[] = [
  { kind: "link", label: "Talk to us", href: links.contact },
];
