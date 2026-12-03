import { CommandLine } from "./command-line";
import { startCommand } from "./commands";
import { TalkLink } from "./cta";
import { links } from "./links";
import { Logo } from "./logo";
import { NAV } from "./nav";

const FOOTER_LINK = "text-text-secondary transition-colors hover:text-text-primary";

type Column = { title: string; links: readonly { label: string; href: string }[] };

// The header's menus (nav.ts) as columns, a column per group with its
// pages, so the header and the footer never drift apart; then the footer's
// own.
const MENU_COLUMNS: readonly Column[] = NAV.flatMap((item) =>
  item.kind === "menu"
    ? item.groups.map((group) => ({
        title: group.heading,
        links: group.entries.map(({ label, href }) => ({ label, href })),
      }))
    : [],
);

const COLUMNS: readonly Column[] = [
  {
    title: "Get started",
    links: [
      { label: "Quickstart", href: links.quickstart },
      { label: "Documentation", href: links.docs },
      { label: "llms.txt", href: links.llms },
    ],
  },
  {
    title: "Project",
    links: [
      { label: "GitHub", href: links.github },
      { label: "Issues", href: links.issues },
      { label: "Discord", href: links.discord },
      { label: "Changelog", href: links.changelog },
      { label: "Pricing", href: links.pricing },
      { label: "Choose a version", href: links.chooseVersion },
    ],
  },
  {
    // Zitadel v4 has no place in the header or on the front page: its
    // customers find their way here, on the console's sign-in, in the docs'
    // banner, on Choose a version and on a planned feature v4 has today.
    title: "Zitadel v4",
    links: [
      { label: "Sign in to v4", href: links.v4SignIn },
      { label: "v4 docs", href: links.v4Docs },
      { label: "For v4 customers", href: links.forV4 },
    ],
  },
  {
    // Who builds Zitadel, and the way to talk to us, on every page (the
    // header has none).
    title: "Company",
    links: [
      { label: "About", href: links.about },
      { label: "Blog", href: links.blog },
      { label: "Careers", href: links.careers },
      { label: "Help center", href: links.help },
      { label: "Talk to us", href: links.contact },
    ],
  },
  {
    // Zitadel's policies (legal/documents.ts), how to report a
    // vulnerability, its trust center, and the split licensing: the server's
    // AGPL beside the SDKs' and components' MIT (repo-root LICENSING.md).
    title: "Legal",
    links: [
      { label: "Privacy", href: links.privacy },
      { label: "Terms", href: links.terms },
      { label: "All legal", href: links.legal },
      { label: "Security", href: links.security },
      { label: "Trust center", href: links.trust },
      { label: "Licensing", href: links.licensing },
    ],
  },
];

/** A footer column: its heading over its links. */
function Block({ column }: { column: Column }) {
  return (
    <div className="flex flex-col gap-3">
      <h2 className="font-mono text-text-muted text-xs leading-4">{column.title}</h2>
      <ul className="flex flex-col gap-2">
        {column.links.map((link) => (
          <li key={link.label}>
            {link.href === links.contact ? (
              <TalkLink placement="footer" className={FOOTER_LINK} />
            ) : (
              <a href={link.href} className={FOOTER_LINK}>
                {link.label}
              </a>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

/**
 * The page's end: the logo with the line it stands for beside the command
 * that starts Zitadel, to copy on the way out, over the ways on: the
 * platform's groups, a column each, then the docs, the project and the
 * legal pages, the trust center among them. The theme menu is in the header
 * (site-header.tsx).
 */
export function SiteFooter() {
  return (
    <footer className="border-border-primary border-t">
      <div className="mx-auto flex max-w-6xl flex-col gap-12 px-6 py-12 md:gap-14 md:py-16">
        <div className="flex flex-col items-start gap-x-10 gap-y-4 md:flex-row md:items-center md:justify-between">
          <div className="flex flex-col items-start gap-3">
            <a href="/" aria-label="Zitadel preview home" className="rounded-sm">
              <Logo id="footer-logo" className="h-6 w-auto" autoplay />
            </a>
            <p className="text-sm text-text-muted leading-6">
              The auth platform you and your agent run.
            </p>
          </div>
          <div className="rounded-lg border border-window-border bg-window px-3 py-1 font-mono text-xs leading-7">
            <CommandLine command={startCommand} placement="footer" />
          </div>
        </div>
        <nav
          aria-label="Footer"
          className="grid grid-cols-2 gap-x-8 gap-y-10 text-sm sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-9"
        >
          {[...MENU_COLUMNS, ...COLUMNS].map((column) => (
            <Block key={column.title} column={column} />
          ))}
        </nav>
      </div>
    </footer>
  );
}
