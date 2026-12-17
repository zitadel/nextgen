import { Link, useMatch, useMatchRoute } from "@tanstack/react-router";
import { ArrowLeft, ChevronLeft, ChevronRight } from "lucide-react";
import { type ReactNode, useEffect, useState } from "react";

import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarRail,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar";
import { ZitadelLogo } from "@/components/zitadel-logo";

import { EventFilters, EventViewPicker } from "@/features/events/components/events-nav";

import { useBackToApp, useRememberApp, useReturnFocusToAccountRow } from "./back-to-app";
import { ContextSwitcher } from "./context-switcher";
import { SearchDialog, SearchTrigger, useSearchShortcut } from "./search";
import {
  PROJECT_SETTINGS_PATH,
  TEAM_PATH,
  useAccountListItems,
  useNavItems,
  useSettingsListItems,
} from "./use-nav-items";
import { useRootSearch } from "@/features/platform/access";
import { usePlatformSelected } from "@/features/projects/project-scope";
import { useMediaQuery } from "@/hooks/use-media-query";
import { SIDEBAR_EXTENDED_QUERY } from "@/hooks/use-mobile";
import { cn } from "@/lib/utils";
import type { NavView } from "@/nav";
import { BACK_TO_APP, SETTINGS_PATH, type ShellUser, UserMenuItem } from "./user-menu";

/**
 * Console shell built on shadcn's `Sidebar` block. `collapsible="icon"` gives
 * the 256px → 48px icon-rail collapse with tooltips, ⌘/Ctrl+B, mobile
 * off-canvas, and rail, all from the component. It starts extended from 1024px
 * and as the rail below, until the person chooses (`useSidebarOpen`). The
 * sidebar's header carries the logo and the collapse toggle, and search heads
 * its list; the context bar (project and team switchers) sits at the top of
 * the content column. Colours come from `@zitadel/design-tokens` via the
 * shadcn utility names; the sidebar surface uses `background` per the design
 * (see `ui/sidebar.tsx`).
 *
 * Every screen of the app is drawn in this one frame (D27). What changes with
 * where the person is is the sidebar's list (`useShellView`) and the bar,
 * never the frame, so going from a project to Projects moves nothing else.
 * Projects is the root's, which holds the root as the selection, never the
 * project left behind (D44). Project settings opens a list of its own (D40).
 * Opening a list from a row of another slides it in from the right, and the
 * way back from the left (`useListEntrance`).
 *
 * Account settings, which the account menu opens, is apart from the app: its
 * sidebar is Back to app and its pages, it has no bar, and it replaces the
 * app's sidebar without a slide.
 */
export function AppShell({
  children,
  user,
  onSignOut,
}: {
  children: ReactNode;
  /** Signed-in identity shown in the sidebar footer (Console ADR 0003). */
  user?: ShellUser;
  /** Sign-out action for the footer user menu. */
  onSignOut?: () => void;
}) {
  const view = useShellView();
  // The platform project is the root, so its Events search above every project.
  const atPlatform = usePlatformSelected();
  const [searchOpen, setSearchOpen] = useSearchShortcut();
  // Account settings has no toggle: the viewport alone decides there.
  const fixed = view === "settings";
  const [sidebarOpen, setSidebarOpen] = useSidebarOpen(fixed);
  useRememberApp(view, user?.userId);
  useReturnFocusToAccountRow(view);

  return (
    <SidebarProvider open={sidebarOpen} onOpenChange={setSidebarOpen} toggleable={!fixed}>
      <SearchDialog
        open={searchOpen}
        onOpenChange={setSearchOpen}
        userId={user?.userId}
        allProjects={view === "account" || view === "settings" || (view === "events" && atPlatform)}
      />
      <AppSidebar
        view={view}
        user={user}
        onSignOut={onSignOut}
        onSearch={() => setSearchOpen(true)}
      />
      {/* `min-w-0` because the inset is a flex item, and a flex item's default
          `min-width: auto` makes it grow to fit its widest content instead of
          letting that content scroll. Without it a table wider than the viewport
          stretches the whole page and the window scrolls sideways, rather than
          the table scrolling inside its own card. */}
      <SidebarInset className={cn("min-w-0", view === "settings" && "pt-8")}>
        {/* Account settings is apart from every project: no bar names one, and
            its pages start 32px lower in the bar's place. */}
        {view !== "settings" && <ContextBar view={view} userId={user?.userId} />}
        {children}
      </SidebarInset>
    </SidebarProvider>
  );
}

/** The console's home: Projects, the list of every project. */
const HOME_ROUTE = "/_authed/projects/";

/** The person's profile, Account settings' first page. */
const ACCOUNT_ROUTE = "/_authed/account/";

/** Events, whose list replaces the project's on the screen and under an event's drawer. */
const EVENTS_PATH = "/events";

/**
 * Which of the sidebar's lists is showing, and the **URL** decides: the route,
 * and whether the project it is drawn for is the reserved platform project,
 * whose screens are the root's (D42).
 *
 * Projects is above every project, so it lists the root's screens, and so
 * does any screen of the platform project; the person's profile (`/account`)
 * and `/settings` with anything beneath it list Account settings' pages, and
 * so do the platform project's own Settings pages, which are the root's; `/project`
 * with anything beneath it lists the selected project's Settings pages (D40);
 * `/events` with anything beneath it lists Events' views and filters (D30);
 * a team with anything beneath it lists the team's pages (Console ADR 0005 §2);
 * everything else lists the selected project's. Deriving it from the URL
 * rather than from component state is what lets a settings or events URL
 * survive a refresh, and it keeps the shell consistent with ADR 0001's
 * route-driven nav.
 */
function useShellView(): NavView {
  const matchRoute = useMatchRoute();
  const atHome = !!useMatch({ from: HOME_ROUTE, shouldThrow: false });
  const atAccount = !!useMatch({ from: ACCOUNT_ROUTE, shouldThrow: false });
  // So is every screen drawn for the platform project: it is the root's.
  const atPlatform = usePlatformSelected();
  // Account settings: the person's profile, and what Settings lists beside it.
  if (atAccount || matchRoute({ to: SETTINGS_PATH, fuzzy: true })) return "settings";
  if (matchRoute({ to: PROJECT_SETTINGS_PATH, fuzzy: true })) {
    return atPlatform ? "settings" : "project-settings";
  }
  if (matchRoute({ to: EVENTS_PATH, fuzzy: true })) return "events";
  if (matchRoute({ to: TEAM_PATH, fuzzy: true })) return "team";
  return atHome || atPlatform ? "account" : "portal";
}

/**
 * Home is the selected project's Overview. On a screen above every project it
 * is the project the `_authed` guard picks, or Projects when the person has to
 * choose. For the platform (D42), which has no Overview, it is Projects, the
 * root's first screen, holding the platform (D44).
 */
function HomeLink({ className }: { className: string }) {
  const rootSearch = useRootSearch();
  const atPlatform = usePlatformSelected();
  const props = { "aria-label": "Home", className: `inline-flex items-center ${className}` };
  const logo = <ZitadelLogo className="h-auto w-20" />;
  return atPlatform ? (
    <Link to="/projects" search={rootSearch} {...props}>
      {logo}
    </Link>
  ) : (
    <Link to="/" {...props}>
      {logo}
    </Link>
  );
}

/**
 * Whether the sidebar is extended. Until the person opens or closes it (the
 * toggle, ⌘/Ctrl+B, or Events' button to its filters), the viewport decides,
 * and follows a resize. Their choice then holds at every width: the component
 * keeps it in the `sidebar_state` cookie, which is read back here. With
 * `viewportOnly` the choice is set aside and kept as it was.
 */
function useSidebarOpen(viewportOnly: boolean): [boolean, (open: boolean) => void] {
  const wide = useMediaQuery(SIDEBAR_EXTENDED_QUERY);
  const [chosen, setChosen] = useState(readSidebarChoice);
  return [viewportOnly ? wide : (chosen ?? wide), setChosen];
}

function readSidebarChoice(): boolean | undefined {
  if (typeof document === "undefined") return undefined;
  const match = document.cookie.match(/(?:^|;\s*)sidebar_state=(true|false)/);
  return match ? match[1] === "true" : undefined;
}

/**
 * The sidebar's top band: the logo with the collapse toggle beside it, 60px
 * tall. The logo starts 16px in, on the rows' glyphs. In the icon rail the
 * logo goes and the toggle stands on the rows' squares: there is no room for
 * both, and the toggle brings the logo back.
 */
const BRAND_HEADER =
  "h-15 shrink-0 flex-row items-center justify-between px-4 py-0 group-data-[collapsible=icon]:px-2.5";

/** The design's `Sidebar / Header Button`: 28px square around a 16px glyph. */
const HEADER_BUTTON = "size-7! text-sidebar-foreground";

/**
 * The sidebar: the brand header, search, the list `view` names, and the
 * account in the footer. Every list collapses to the same 48px icon rail.
 *
 * Account settings is apart from the app: Back to app heads its list, and it
 * has no logo, toggle, search or account row.
 */
function AppSidebar({
  view,
  user,
  onSignOut,
  onSearch,
}: {
  view: NavView;
  user?: ShellUser;
  onSignOut?: () => void;
  onSearch: () => void;
}) {
  if (view === "settings") return <AccountSettingsSidebar userId={user?.userId} />;

  return (
    <Sidebar collapsible="icon">
      <BrandHeader />

      {/* Clips sideways so a list sliding in never draws a scrollbar. */}
      <SidebarContent className="gap-0 overflow-x-hidden">
        {/* Search heads the list, as Vercel's `Find` does: in the top bar it
            sat a row above a list's own search (D27). */}
        <SidebarGroup className="py-0">
          <SidebarMenu>
            <SearchTrigger onOpen={onSearch} />
          </SidebarMenu>
        </SidebarGroup>
        <NavList view={view} />
      </SidebarContent>

      <SidebarFooter>
        <SidebarMenu>
          <UserMenuItem user={user} onSignOut={onSignOut} />
        </SidebarMenu>
      </SidebarFooter>

      <SidebarRail />
    </Sidebar>
  );
}

/**
 * Account settings' sidebar: Back to app, then its pages. On a phone it is the
 * rail alone, so the sheet the account menu was opened from closes.
 */
function AccountSettingsSidebar({ userId }: { userId?: string }) {
  const { setOpenMobile } = useSidebar();
  useEffect(() => setOpenMobile(false), [setOpenMobile]);
  return (
    <Sidebar collapsible="icon">
      <SidebarHeader>
        <SidebarMenu>
          <BackToApp userId={userId} />
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent className="gap-0 overflow-x-hidden">
        <NavList view="settings" />
      </SidebarContent>
    </Sidebar>
  );
}

/** Logo lockup, linking home, and the collapse toggle; the toggle alone in the rail. */
function BrandHeader() {
  return (
    <SidebarHeader className={BRAND_HEADER}>
      <HomeLink className="text-sidebar-foreground group-data-[collapsible=icon]:hidden" />
      <SidebarTrigger className={HEADER_BUTTON} />
    </SidebarHeader>
  );
}

/** What assistive tech calls each list. */
const NAV_LABEL: Record<NavView, string> = {
  portal: "Primary",
  account: "Account",
  settings: "Account settings",
  "project-settings": "Project settings",
  events: "Events",
  team: "Team",
};

/**
 * The sidebar's nav: one flat list of the view's routes (`staticData.nav`,
 * Console ADR 0001). Portal is the project's screens. Account is the root's
 * list, what sits above every project: Projects, the home, then the reserved
 * platform project's screens for someone who may act on it, then Settings
 * (D42, `useAccountListItems`). Those screens are a project's own, drawn for
 * the platform project, which their rows select; a customer's project is
 * reached by choosing it.
 * Account settings' list is the person's Profile, the platform project's
 * Settings pages, then what an add-on lists (`useSettingsListItems`), under
 * Back to app in the sidebar's header. A row stays marked on the screens
 * beneath it, so a resource's detail keeps its list marked. The project's
 * Project settings row opens a list the same way, under a heading that leads
 * back to the project: its General and Members pages (D40).
 *
 * Events is one screen's own list, under a heading that leads back to the
 * project's, or to the root's for the platform project's Events (D42): a
 * picker of the list's views, not routes, and its filters in a group of
 * their own (D30). The events feature draws both.
 *
 * A team's list is its pages, Users then Team settings (Console ADR 0005
 * §2). Their paths carry the team's id, which each row's
 * link keeps from the URL.
 *
 * Rows are 32px with no gap, the glyph 8px in and the label 8px after it.
 * They keep that height in the rail, so collapsing moves nothing vertically.
 */
function NavList({ view }: { view: NavView }) {
  const own = useNavItems(view);
  const account = useAccountListItems();
  const settings = useSettingsListItems();
  const items = view === "account" ? account : view === "settings" ? settings : own;
  const matchRoute = useMatchRoute();
  const entrance = useListEntrance(view);
  // Whether the screen is drawn for the platform project (D42): its rows are
  // the marked ones then, and Events' list leads back to the root's.
  const atPlatform = usePlatformSelected();

  return (
    // Keyed by the list, so a new one mounts and plays its entrance once.
    <div key={view} className={cn("flex flex-col gap-2", entrance)}>
      <SidebarGroup
        role="navigation"
        aria-label={NAV_LABEL[view]}
        // Account settings' rows start 8px under its Back to app band, and
        // Events' filters follow its view closer than a list ends.
        className={view === "settings" ? "py-2" : view === "events" ? "pt-3 pb-2" : "py-3"}
      >
        <SidebarMenu className="gap-0">
          {view === "project-settings" && (
            <ListHeading name={NAV_LABEL["project-settings"]} to="/" back="the project" />
          )}
          {/* `/` is where a project lands, whichever screen that is. */}
          {view === "events" &&
            (atPlatform ? (
              <ListHeading name="Events" to="/projects" back="Projects" />
            ) : (
              <ListHeading name="Events" to="/" back="the project" />
            ))}
          {view === "events" && <EventViewPicker />}
          {items.map(({ to, project, nav: { icon: Icon, label: name } }) => (
            <SidebarMenuItem key={to}>
              <SidebarMenuButton
                asChild
                // A row of the platform project's is marked only while the
                // screen is drawn for it: Projects' own rows read the selection.
                // A project's Overview is marked on itself alone: the others
                // sit beneath its path.
                isActive={!!matchRoute({ to, fuzzy: to !== "/" }) && (!project || atPlatform)}
                tooltip={name}
                className={NAV_ROW}
              >
                {/* A row of the root's that is the platform project's screen
                    selects that project (D42); every other row keeps the
                    selection, which `_authed` retains. */}
                <Link to={to} search={project ? { project } : undefined} title={name}>
                  <Icon aria-hidden strokeWidth={1.5} />
                  {/* Cut short itself: with the arrow after it, it is no
                      longer the button's last child, which is what the
                      button truncates. */}
                  <span className="truncate">{name}</span>
                  {opensList(view, to) && (
                    // The account row's arrow in the footer, which opens a menu
                    // as this row opens a list. Not drawn in the rail.
                    <ChevronRight
                      aria-hidden
                      strokeWidth={1.5}
                      data-opens-list
                      className="text-sidebar-foreground ml-auto group-data-[collapsible=icon]:hidden"
                    />
                  )}
                </Link>
              </SidebarMenuButton>
            </SidebarMenuItem>
          ))}
        </SidebarMenu>
      </SidebarGroup>
      {view === "events" && <EventFilters />}
    </div>
  );
}

/** A row at rest is muted; the screen it is on is not, at the same weight. */
const NAV_ROW = "text-muted-foreground data-[active=true]:font-normal";

/**
 * How deep each list sits: Projects' and a project's are where the console
 * starts; Project settings' and Events' open from a row of one (D30, D40),
 * as Account settings' does from the root's Settings row, and a team's from
 * a row of the Teams screen.
 */
const LIST_DEPTH: Record<NavView, number> = {
  portal: 0,
  account: 0,
  settings: 1,
  "project-settings": 1,
  events: 1,
  team: 1,
};

/** The list a row's screen shows, where it is not the project's or the account's. */
function listOf(to: string): NavView | undefined {
  const under = (path: string) => to === path || to.startsWith(`${path}/`);
  if (under(SETTINGS_PATH)) return "settings";
  if (under(PROJECT_SETTINGS_PATH)) return "project-settings";
  if (under(EVENTS_PATH)) return "events";
  if (under(TEAM_PATH)) return "team";
  return undefined;
}

/**
 * Whether a row of the list `view` names swaps the sidebar for a list one
 * level down (Events and Project settings in a project's list, Settings in
 * the account's), rather than opening a screen beside it. Such a row carries
 * an arrow, so the swap is no surprise. A row of the list it is already in
 * (Account settings' Profile) does not: the rule is the depth, so a new list
 * needs no change here.
 */
function opensList(view: NavView, to: string): boolean {
  const target = listOf(to);
  return target !== undefined && LIST_DEPTH[target] > LIST_DEPTH[view];
}

/** A short fade and slide, with the design's motion tokens; none for reduced motion. */
const LIST_MOTION =
  "animate-in fade-in-0 duration-(--zl-duration-base) ease-(--zl-easing-decelerate) motion-reduce:animate-none";

/**
 * The entrance of the list `view` names, as Vercel's sidebar plays it: in from
 * the right going down into a list, in from the left on the way back up, so
 * the person sees which way they went. The first list drawn and a swap between
 * two at one depth (a project's and Projects') stay still. The view it last
 * saw is state, adjusted while rendering, so the class is there on the new
 * list's first paint.
 */
function useListEntrance(view: NavView): string | undefined {
  const [shown, setShown] = useState(view);
  const [entrance, setEntrance] = useState<string>();
  if (view !== shown) {
    const step = LIST_DEPTH[view] - LIST_DEPTH[shown];
    setShown(view);
    setEntrance(
      step > 0
        ? `${LIST_MOTION} slide-in-from-right-4`
        : step < 0
          ? `${LIST_MOTION} slide-in-from-left-4`
          : undefined,
    );
  }
  return entrance;
}

/**
 * Heads a list that a row of another list opened, as Vercel's does: the
 * list's name, and the way back up to the list it came from (D30, D40). It is
 * a row of the left nav, which is how the console moves up (D13). In the icon
 * rail it is the chevron alone.
 */
function ListHeading({
  name,
  to,
  back,
}: {
  name: string;
  to: "/projects" | "/";
  /** Where the row leads, as a sentence ends: "Back to Projects". */
  back: string;
}) {
  return (
    <SidebarMenuItem>
      <SidebarMenuButton asChild tooltip={`Back to ${back}`} className={NAV_ROW}>
        {/* The name keeps the visible label and says where the row leads. */}
        <Link to={to} aria-label={`${name}: back to ${back}`}>
          <ChevronLeft aria-hidden strokeWidth={1.5} />
          <span>{name}</span>
        </Link>
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}

/**
 * Heads Account settings: the way back to the screen it was opened from
 * (`useBackToApp`). The arrow alone in the rail.
 */
function BackToApp({ userId }: { userId?: string }) {
  const back = useBackToApp(userId);
  return (
    <SidebarMenuItem>
      <SidebarMenuButton asChild tooltip="Back to app" className={`${NAV_ROW} font-light`}>
        <Link {...back} {...{ [BACK_TO_APP]: "" }}>
          <ArrowLeft aria-hidden strokeWidth={1.5} />
          <span>Back to app</span>
        </Link>
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}

/**
 * The top bar: the way from the root down to the project, and the team on a
 * team's page (D44). 56px and ruled underneath. Search and the collapse toggle
 * live in the sidebar and the theme in the account menu, so the bar carries
 * none of them.
 */
function ContextBar({ view, userId }: { view: NavView; userId?: string }) {
  // The root's screens: Projects, above every project, and any drawn for the
  // platform project (D42). The bar names the root on them, never a project
  // (D44). Account settings has no bar.
  const atPlatform = usePlatformSelected();
  const root = view === "account" || atPlatform;
  return (
    <div className={TOP_BAR}>
      {/* The signed-in person, whose recent projects the switcher keeps. */}
      <ContextSwitcher userId={userId} root={root} />
    </div>
  );
}

/** 56px, ruled underneath. */
const TOP_BAR =
  "sticky top-0 z-10 flex h-14 shrink-0 items-center gap-4 border-b border-border bg-background px-2 md:px-4";
