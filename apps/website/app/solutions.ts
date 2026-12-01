// The solutions, a page each under /solutions/ (solution-page.tsx): how the
// platform's pieces fit for one kind of customer, as a diagram. The header's
// Solutions menu (nav.ts), the footer, the sitemap and /llms.txt read them
// from here. A solution is listed only once most of its journey ships
// (AGENTS.md); service accounts and agent identity have none yet.

export type SolutionSlug = "b2c" | "b2b";

export type Solution = {
  slug: SolutionSlug;
  /** Its one name, wherever the site names it: menu, page, footer, /llms.txt. */
  name: string;
  /** The line under its name in the menu and /llms.txt. */
  line: string;
  /** The page's H1. */
  title: string;
  /** The line under it. */
  subtitle: string;
  /** The page's title tag, worded as people search for it. */
  metaTitle: string;
  /** The page's description for search engines and shares. */
  description: string;
};

export const SOLUTIONS: readonly Solution[] = [
  {
    slug: "b2c",
    name: "B2C",
    line: "Sign-up and sign-in for consumer apps, in your app.",
    title: "Every stage of your users' accounts.",
    subtitle: "Sign-up and sign-in today, in your app. The rest of an account's life is next.",
    metaTitle: "Customer identity for consumer apps (B2C) — Zitadel",
    description:
      "Sign-up and sign-in inside your consumer app: passkeys first, Google or any OpenID Connect provider, and your own fields at sign-up, run by your agent.",
  },
  {
    slug: "b2b",
    name: "B2B",
    line: "A team for each business customer, in one project.",
    title: "One project. A team for every customer.",
    subtitle: "Your customers side by side, each a team of its own, with everything on record.",
    metaTitle: "B2B authentication and multi-tenancy for SaaS — Zitadel",
    description:
      "Sell your software to companies: a team for each customer inside one project, OpenID Connect single sign-on, and every sign-in and change on record, run by your agent.",
  },
];

/** A solution's page. */
export function solutionPath(slug: SolutionSlug): string {
  return `/solutions/${slug}`;
}

/** The solution behind `slug`. */
export function solutionOf(slug: SolutionSlug): Solution {
  const solution = SOLUTIONS.find((each) => each.slug === slug);
  if (!solution) throw new Error(`no solution ${slug}`);
  return solution;
}
