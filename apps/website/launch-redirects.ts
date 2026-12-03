// The launch's redirect map: every address today's zitadel.com serves, and
// where it goes once this website takes over the domain. A placeholder for
// the decision, not yet wired: next.config.ts' redirects() takes an entry
// once its `status` is "decided". Today's addresses are the current site's
// sitemap (zitadel.com/sitemap-0.xml), its blog and its sign-in paths, as
// they answered on 2026-12-03.
//
// Three kinds of entry:
// - `same`: the new website serves the path itself, so nothing to do.
// - `redirect`: a permanent redirect to `to`.
// - `v4`: Zitadel v4's customer portal keeps serving it. The new website
//   must not answer these: the domain's routing sends them to v4's app
//   before this website sees them. That is the hosting's job (vercel.json
//   or the edge in front), and the one part of this map that breaks
//   customers if it is missed.

export type LaunchRedirect = {
  /** Today's path on zitadel.com; `:path*` matches everything under it. */
  from: string;
  kind: "same" | "redirect" | "v4";
  /** Where a `redirect` goes. */
  to?: string;
  status: "decided" | "proposed" | "todo";
  note?: string;
};

export const LAUNCH_REDIRECTS: readonly LaunchRedirect[] = [
  // Zitadel v4's customer portal: unchanged at launch.
  {
    from: "/login",
    kind: "v4",
    status: "decided",
    note: "v4 sign-in. Linked from the footer, /zitadel-v4, Choose a version, planned features and the console.",
  },
  { from: "/register", kind: "v4", status: "decided", note: "v4 registration." },
  { from: "/admin/:path*", kind: "v4", status: "decided", note: "The v4 customer portal." },
  {
    from: "/api/auth/:path*",
    kind: "v4",
    status: "todo",
    note: "TODO(engineering): the portal's own sign-in calls. Confirm every path the v4 portal needs on zitadel.com.",
  },

  // Pages the new website has at the same address.
  { from: "/", kind: "same", status: "decided" },
  { from: "/about", kind: "same", status: "decided" },
  { from: "/contact", kind: "same", status: "decided" },
  {
    from: "/pricing",
    kind: "same",
    status: "decided",
    note: "The free notice says v4 plans stay as they are.",
  },
  { from: "/legal", kind: "same", status: "decided" },
  { from: "/vulnerability", kind: "same", status: "decided", note: "Already in next.config.ts." },

  // Pages with a new home.
  { from: "/features", kind: "redirect", to: "/platform", status: "proposed" },
  { from: "/self-hosted", kind: "redirect", to: "/platform/self-hosting", status: "proposed" },
  {
    from: "/zitadel-cloud",
    kind: "redirect",
    to: "/platform/self-hosting",
    status: "proposed",
    note: "Self-hosting's page covers our cloud too. TODO: or /pricing.",
  },
  {
    from: "/next",
    kind: "redirect",
    to: "/",
    status: "proposed",
    note: "The preview's teaser page.",
  },
  {
    from: "/pricing/detail",
    kind: "redirect",
    to: "/pricing",
    status: "todo",
    note: "TODO(marketing): v4's plan details. Do v4 customers need them somewhere, e.g. the v4 docs?",
  },
  { from: "/form-submission", kind: "redirect", to: "/contact", status: "proposed" },
  {
    from: "/gdpr",
    kind: "redirect",
    to: "/legal/data-processing-agreement",
    status: "proposed",
  },
  {
    from: "/license-faq",
    kind: "redirect",
    to: "/legal",
    status: "todo",
    note: "TODO(legal): the licence FAQ has no page yet.",
  },

  // Pages with no counterpart yet: decide to rebuild, redirect or retire.
  {
    from: "/usecases",
    kind: "redirect",
    to: "/",
    status: "todo",
    note: "TODO(marketing): use-case pages. Retire, or rebuild for the latest Zitadel?",
  },
  {
    from: "/iot",
    kind: "redirect",
    to: "/",
    status: "todo",
    note: "TODO(marketing): as /usecases.",
  },
  {
    from: "/financial-services",
    kind: "redirect",
    to: "/",
    status: "todo",
    note: "TODO(marketing): as /usecases.",
  },
  {
    from: "/startup",
    kind: "redirect",
    to: "/pricing",
    status: "todo",
    note: "TODO(marketing): the startup programme. Does it continue while Zitadel is free?",
  },
  {
    from: "/technical-advisory",
    kind: "redirect",
    to: "/contact",
    status: "todo",
    note: "TODO(sales): is technical advisory still offered, and for which version?",
  },
  {
    from: "/referral-program",
    kind: "redirect",
    to: "/contact",
    status: "todo",
    note: "TODO(sales): partner programmes. Keep a page?",
  },
  {
    from: "/deal-registration",
    kind: "redirect",
    to: "/contact",
    status: "todo",
    note: "TODO(sales): as /referral-program.",
  },

  // Whole sections.
  {
    from: "/blog/:path*",
    kind: "same",
    status: "todo",
    note: "TODO(marketing): about 60 posts. Keep every slug when the posts move, or links and search traffic break.",
  },
  {
    from: "/docs/:path*",
    kind: "same",
    status: "todo",
    note: "TODO(engineering): the latest docs take /docs. A v4 path they don't have offers the same path on v4's docs (apps/docs not-found). Redirect automatically instead, once v4's docs address is decided?",
  },
];
