import { entryPath, readChangelog } from "./changelog/entries";
import { DATE } from "./changelog/entry";
import { GetStartedButton } from "./cta";
import { Disclosure } from "./disclosure";
import { GitHubMark } from "./github-mark";
import { links } from "./links";
import { Logo } from "./logo";
import { NAV, type NavGroup } from "./nav";
import type { FeatureSlug } from "./platform";
import { PlannedTag } from "./sections";
import { ThemeMenu, ThemeSwitch } from "./theme-toggle";

const NAV_LINK =
  "flex h-9 items-center rounded-xl px-3 text-text-secondary transition-colors hover:bg-tint/[0.06] hover:text-text-primary aria-[current=page]:text-text-primary";

// A menu's panel: a plane of the bar's glass under it, as the agency drew
// it.
const PANEL =
  "absolute top-full z-50 mt-3 rounded-2xl border border-tint/10 bg-window p-3 text-left shadow-(--window-shadow)";

/**
 * A menu's group: `heading`, quiet, over its pages, each its name alone,
 * with the Planned tag for a feature not built yet. The list carries the
 * heading as its name, which a screen reader reads once.
 */
function Group({ group, current }: { group: NavGroup; current?: string }) {
  return (
    <div className="flex flex-col gap-1">
      <p aria-hidden="true" className="px-3 pt-2 pb-1.5 text-sm text-text-muted leading-5">
        {group.heading}
      </p>
      <ul aria-label={group.heading} className="flex flex-col">
        {group.entries.map((entry) => (
          <li key={entry.href}>
            <a
              href={entry.href}
              aria-current={current !== undefined && entry.id === current ? "page" : undefined}
              className="flex h-9 items-center gap-2 whitespace-nowrap rounded-xl px-3 font-semibold text-sm text-text-primary leading-5 transition-colors hover:bg-tint/[0.06] aria-[current=page]:bg-tint/[0.06]"
            >
              {entry.label}
              {entry.planned && <PlannedTag />}
            </a>
          </li>
        ))}
      </ul>
    </div>
  );
}

// How many of the changelog's newest entries its panel previews.
const RECENT = 4;

/**
 * The changelog's panel: its newest entries, each its title over the day it
 * landed, linking its page, and under them the way to the whole changelog.
 * Read when the site builds (changelog/entries.ts), so a new entry reaches
 * the header with the deploy that brings it.
 */
function Recent() {
  const entries = readChangelog().entries.slice(0, RECENT);
  return (
    <div className="flex w-[22rem] flex-col">
      <p aria-hidden="true" className="px-3 pt-2 pb-1.5 text-sm text-text-muted leading-5">
        Recently shipped
      </p>
      <ul aria-label="Recently shipped" className="flex flex-col">
        {entries.map((entry) => (
          <li key={entry.slug}>
            <a
              href={entryPath(entry.slug)}
              className="flex flex-col gap-0.5 rounded-xl px-3 py-2 transition-colors hover:bg-tint/[0.06]"
            >
              <span className="text-pretty font-semibold text-sm text-text-primary leading-5">
                {entry.title}
              </span>
              <time dateTime={entry.date} className="font-mono text-text-muted text-xs leading-5">
                {DATE.format(new Date(entry.date))}
              </time>
            </a>
          </li>
        ))}
      </ul>
      <a
        href={links.changelog}
        className="mt-1 flex h-9 items-center border-window-border border-t px-3 pt-1 text-sm text-text-secondary transition-colors hover:text-text-primary"
      >
        See the changelog
      </a>
    </div>
  );
}

function Chevron() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 16 16"
      fill="none"
      className="size-3.5 transition-transform group-aria-expanded:rotate-180"
    >
      <path
        d="M4 6l4 4 4-4"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

/** Three lines while the phone's menu is closed, a cross while it is open. */
function MenuIcon() {
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      className="size-[1.125rem]"
    >
      <path d="M2.5 4.5h11M2.5 8h11M2.5 11.5h11" className="group-aria-expanded:hidden" />
      <path d="M4 4l8 8M12 4l-8 8" className="hidden group-aria-expanded:block" />
    </svg>
  );
}

// The bar over the page, on a plane of frosted glass that floats over the
// page as it scrolls, in the shape the agency gave zitadel.com's: the logo
// and, from a laptop up, the top level of app/nav.ts on the left, a menu
// with a chevron or a plain link; the theme's menu (from sm up), GitHub
// (from md up) and the one primary button on the right. A menu's panel
// hangs under the bar from its left edge: its groups side by side, each a
// quiet heading over plain names, no lines under them. Changelog opens a
// panel too, under its own button: its newest entries (Recent). Below a laptop one
// menu holds the top level: every menu's groups under their headings, then
// the links, and below sm the theme. The bar keeps its place (h-16).
/** The page the header marks as current: a feature's, or one of the site's own. */
export type CurrentPage =
  | "changelog"
  | "product"
  | "classic"
  | "pricing"
  | "choose-version"
  | FeatureSlug;

// A feature's page belongs to the product: its link is marked current there.
const OWN_PAGES: readonly string[] = [
  "changelog",
  "product",
  "classic",
  "pricing",
  "choose-version",
];
function isCurrent(id: string | undefined, current: CurrentPage | undefined): boolean {
  if (id === undefined || current === undefined) return false;
  return id === current || (id === "product" && !OWN_PAGES.includes(current));
}

export function SiteHeader({ current }: { current?: CurrentPage }) {
  const menus = NAV.flatMap((item) => (item.kind === "menu" ? [item] : []));
  const navLinks = NAV.flatMap((item) => (item.kind === "link" ? [item] : []));
  return (
    <header className="sticky top-0 z-40 h-16 px-3 pt-3 sm:px-4">
      <div className="relative mx-auto flex h-12 max-w-6xl items-center justify-between gap-4 rounded-2xl border border-tint/10 bg-glass pr-1.5 pl-4 shadow-(--glass-shadow) backdrop-blur-xl backdrop-saturate-150">
        <div className="flex items-center gap-3">
          <a href="/" aria-label="Zitadel preview home" className="rounded-sm">
            <Logo id="header-logo" className="h-5 w-auto" autoplay />
          </a>
          {/* Not positioned, so a panel hangs from the bar's own left edge. */}
          <nav aria-label="Main" className="ml-3 hidden items-center gap-0.5 text-sm lg:flex">
            {NAV.map((item) =>
              item.kind === "link" && item.id === "changelog" ? (
                <Disclosure
                  key={item.label}
                  label={
                    <>
                      {item.label}
                      <Chevron />
                    </>
                  }
                  buttonClassName={`group gap-1 ${NAV_LINK} ${
                    current === "changelog" ? "text-text-primary" : ""
                  }`}
                  panelClassName={`${PANEL} left-0`}
                >
                  <Recent />
                </Disclosure>
              ) : item.kind === "link" ? (
                <a
                  key={item.label}
                  href={item.href}
                  aria-current={isCurrent(item.id, current) ? "page" : undefined}
                  className={NAV_LINK}
                >
                  {item.label}
                </a>
              ) : (
                <Disclosure
                  key={item.label}
                  label={
                    <>
                      {item.label}
                      <Chevron />
                    </>
                  }
                  buttonClassName={`group gap-1 ${NAV_LINK}`}
                  panelClassName={`${PANEL} left-0`}
                  unanchored
                >
                  <div className="flex gap-2">
                    {item.groups.map((group) => (
                      <Group key={group.heading} group={group} current={current} />
                    ))}
                  </div>
                </Disclosure>
              ),
            )}
          </nav>
        </div>
        <div className="flex items-center gap-0.5 text-sm">
          <ThemeMenu className="max-sm:hidden" />
          <a
            href={links.github}
            aria-label="Zitadel on GitHub"
            className={`${NAV_LINK} max-md:hidden`}
          >
            <GitHubMark className="size-[1.125rem]" />
          </a>
          <a href={links.signIn} className={`${NAV_LINK} max-sm:hidden`}>
            Sign in
          </a>
          <GetStartedButton />
          <nav aria-label="Main" className="lg:hidden">
            <Disclosure
              label={
                <>
                  <MenuIcon />
                  <span className="sr-only">Menu</span>
                </>
              }
              buttonClassName={`group ${NAV_LINK}`}
              panelClassName={`${PANEL} right-0 w-[calc(100vw-2.25rem)] max-w-[24rem]`}
            >
              <div className="flex max-h-[calc(100svh-5.5rem)] flex-col gap-2 overflow-y-auto">
                {menus.map((menu) => (
                  <div key={menu.label} className="flex flex-col gap-1">
                    {menu.groups.map((group) => (
                      <Group key={group.heading} group={group} current={current} />
                    ))}
                  </div>
                ))}
                <ul className="flex flex-col border-window-border border-t pt-2">
                  {navLinks.map((item) => (
                    <li key={item.label}>
                      <a
                        href={item.href}
                        aria-current={isCurrent(item.id, current) ? "page" : undefined}
                        className="flex h-10 items-center rounded-xl px-3 text-sm text-text-secondary transition-colors hover:bg-tint/[0.05] hover:text-text-primary aria-[current=page]:text-text-primary"
                      >
                        {item.label}
                      </a>
                    </li>
                  ))}
                </ul>
                {/* Below a small tablet the header has no room for the
                    theme menu, so its switch closes this one. */}
                <div className="flex items-center justify-between border-window-border border-t px-3 pt-3 pb-1 sm:hidden">
                  <span className="text-sm text-text-secondary">Theme</span>
                  <ThemeSwitch />
                </div>
              </div>
            </Disclosure>
          </nav>
        </div>
      </div>
    </header>
  );
}
