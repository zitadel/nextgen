import { Link, useMatchRoute } from "@tanstack/react-router";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { type ReactNode, useState } from "react";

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
} from "@/components/ui/sidebar";

import { EventFilters, EventViewPicker } from "@/features/events/components/events-nav";

import { ContextSwitcher } from "./context-switcher";
import { PLATFORM } from "./root-name";
import { ZitadelLogo } from "./logo";
import { SearchDialog, SearchTrigger, useSearchShortcut } from "./search";
import {
  ACCOUNT_PATH,
  PROJECT_SETTINGS_PATH,
  TEAM_PATH,
  useAccountListItems,
  useAccountSettingsListItems,
  useNavItems,
} from "./use-nav-items";
import {
  usePlatformSelected,
  useProjectScope,
  useSelectedProject,
} from "@/features/projects/project-scope";
import { cn } from "@/lib/utils";
import type { NavView } from "@/nav";
import { SETTINGS_PATH, type ShellUser, UserMenuItem } from "./user-menu";

/**
 * Console shell built on shadcn's `Sidebar` block. `collapsible="icon"` gives
 * the 256px → icon-rail collapse with tooltips, ⌘/Ctrl+B, mobile off-canvas, and
 * rail — all from the component. The sidebar's header carries the logo and the
 * collapse toggle, and search heads its list; the context bar (project and
 * team switchers) sits at the top of the content column. Colours come from `@zitadel/design-tokens` via the shadcn utility names;
 * the sidebar surface uses `background` per the design (see `ui/sidebar.tsx`).
 *
 * Every screen is drawn in this one frame (D27). What changes with where the
 * person is is the sidebar's list (`useShellView`) and the bar, never the
 * frame, so going from a project to Projects, and from there into Settings,
 * moves nothing else. Those are the root's, which holds the root as the
 * selection, never the project left behind (D44). Both Settings rows open a list of
 * their own: Projects' the root settings, a project's that project's (D40).
 * Opening a list from a row of another slides it in from the right, and the
 * way back from the left (`useListEntrance`).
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
  // With no project selected there is none to search first.
  const selected = useProjectScope();
  const [searchOpen, setSearchOpen] = useSearchShortcut();

  return (
    <SidebarProvider defaultOpen={readSidebarOpen()}>
      <SearchDialog
        open={searchOpen}
        onOpenChange={setSearchOpen}
        userId={user?.userId}
        allProjects={
          !selected ||
          view === "account" ||
          (atPlatform && (view === "settings" || view === "events"))
        }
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
      <SidebarInset className="min-w-0">
        <ContextBar userId={user?.userId} />
        {children}
      </SidebarInset>
    </SidebarProvider>
  );
}

/** Events, whose list replaces the project's on the screen and under an event's drawer. */
const EVENTS_PATH = "/events";

/**
 * Which of the sidebar's lists is showing, and the **URL** decides: the route,
 * and whether the project it is drawn for is the reserved platform project,
 * whose screens are the root's (D42).
 *
 * `/settings` with anything beneath it lists Settings' pages (D29), under the
 * person's profile, which shows that list too (D93), and so do the platform
 * project's own Settings pages, which are the root's; `/project`
 * with anything beneath it lists the selected project's Settings pages (D40);
 * `/events` with anything beneath it lists Events' views and filters (D30);
 * a team with anything beneath it lists the team's pages (Console ADR 0005 §2);
 * everything else lists the selected project's, or the root's while the
 * platform project is the selection. Projects has no list of its own (D93):
 * it keeps the one the person came from. Deriving it
 * from the URL rather than from component state is what lets a settings or
 * events URL survive a refresh, and it keeps the shell consistent with ADR
 * 0001's route-driven nav.
 */
function useShellView(): NavView {
  const matchRoute = useMatchRoute();
  // Every screen drawn for the platform project is the root's.
  const atPlatform = usePlatformSelected();
  if (matchRoute({ to: SETTINGS_PATH, fuzzy: true })) return "settings";
  // The person's profile heads that list (D93).
  if (matchRoute({ to: ACCOUNT_PATH, fuzzy: true })) return "settings";
  // The platform project's Settings are a project's, as any other's (D93).
  if (matchRoute({ to: PROJECT_SETTINGS_PATH, fuzzy: true })) return "project-settings";
  if (matchRoute({ to: EVENTS_PATH, fuzzy: true })) return "events";
  if (matchRoute({ to: TEAM_PATH, fuzzy: true })) return "team";
  return atPlatform ? "account" : "portal";
}

/**
 * Home is the selected project's Overview, from any screen (D93): `_authed`
 * retains the selection, and picks one for a person who arrives without
 * (`routes/_authed.tsx`). The list of every project is no screen to go home
 * to; the project switcher opens it.
 */
function HomeLink({ className }: { className: string }) {
  return (
    <Link to="/" aria-label="Home" className={`inline-flex items-center ${className}`}>
      <ZitadelLogo className="h-[21px] w-auto" />
    </Link>
  );
}

/** Restore the collapse state shadcn persists in the `sidebar_state` cookie. */
function readSidebarOpen(): boolean {
  if (typeof document === "undefined") return true;
  const match = document.cookie.match(/(?:^|;\s*)sidebar_state=(true|false)/);
  return match ? match[1] === "true" : true;
}

/**
 * The sidebar's top band: the logo with the collapse toggle beside it, 56px
 * tall, level with the top bar. The logo starts 20px in, on the rows' glyphs.
 * In the icon rail the logo goes and the toggle centres — there is no room for
 * both, and the toggle brings the logo back.
 */
const BRAND_HEADER =
  "h-14 shrink-0 flex-row items-center justify-between py-0 pr-3 pl-5 group-data-[collapsible=icon]:justify-center group-data-[collapsible=icon]:p-0";

/** The design's `Sidebar / Header Button`: 28px square around a 16px glyph. */
const HEADER_BUTTON = "size-7! text-sidebar-foreground";

/**
 * The sidebar: the brand header, search, the list `view` names, and the
 * account in the footer. Every list collapses to the same 56px icon rail.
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
  return (
    <Sidebar collapsible="icon">
      <BrandHeader />

      {/* Clips sideways so a list sliding in never draws a scrollbar. */}
      <SidebarContent className="overflow-x-hidden">
        {/* Search heads the list, as Vercel's `Find` does: in the top bar it
            sat a row above a list's own search (D27). */}
        <SidebarGroup className="pt-4 pb-0">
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
  settings: "Settings",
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
 * Settings is that row's own list, under a heading that leads back: the
 * platform project's Settings pages, then what an add-on lists
 * (`useAccountSettingsListItems`). A row stays marked on the screens
 * beneath it, so a resource's detail keeps its list marked. The project's
 * Settings row opens a list the same way, under a heading that leads back to
 * the project: its General and Members pages (D40).
 *
 * Events is one screen's own list, under a heading that leads back to the
 * project's, or to the root's for the platform project's Events (D42): a
 * picker of the list's views, not routes, and its filters in a group of
 * their own (D30). The events feature draws both.
 *
 * A team's list is its pages, under a heading that leads back to Teams
 * (Console ADR 0005 §2). Their paths carry the team's id, which each row's
 * link keeps from the URL.
 *
 * Rows are Vercel's: 36px with a 1px gap, the glyph 12px in and the label 10px
 * after it. They keep that height in the rail, so collapsing moves nothing
 * vertically.
 */
function NavList({ view }: { view: NavView }) {
  const own = useNavItems(view);
  const account = useAccountListItems();
  const settings = useAccountSettingsListItems();
  const items = view === "account" ? account : view === "settings" ? settings : own;
  const matchRoute = useMatchRoute();
  const entrance = useListEntrance(view);
  // Whether the screen is drawn for the platform project (D42): its rows are
  // the marked ones then, and Events' list leads back to the root's.
  const atPlatform = usePlatformSelected();
  // What a heading row's way back is called.
  const home = atPlatform ? PLATFORM : "the project";
  // The account's list says which project its way back leads to, by name
  // once it is read: the bar names none there.
  const selected = useSelectedProject();
  const backTo = atPlatform ? PLATFORM : (selected?.name ?? "project");

  return (
    // Keyed by the list, so a new one mounts and plays its entrance once.
    <div key={view} className={cn("flex flex-col gap-2", entrance)}>
      <SidebarGroup role="navigation" aria-label={NAV_LABEL[view]} className="pt-2 pb-0">
        <SidebarMenu className="gap-px">
          {/* Home is the selection's Overview, the root's too (D93). */}
          {/* Named as the bar names it; the way back names the project (D93). */}
          {view === "settings" && <ListHeading name={ACCOUNT_SETTINGS} to="/" back={backTo} />}
          {view === "project-settings" && <ListHeading name="Settings" to="/" back={home} />}
          {/* `/` is where a project lands, whichever screen that is. */}
          {view === "events" && <ListHeading name="Events" to="/" back={home} />}
          {view === "events" && <EventViewPicker />}
          {view === "team" && <ListHeading name="Team" to="/teams" back="Teams" />}
          {items.map(({ to, project, nav: { icon: Icon, label: name } }) => (
            <SidebarMenuItem key={to}>
              <SidebarMenuButton
                asChild
                // A row of the platform project's is marked only while the
                // screen is drawn for it: Projects' own rows read the selection.
                // A list's first page (a project's and a team's Overview) is
                // marked on itself alone: the others sit beneath its path.
                isActive={
                  !!matchRoute({ to, fuzzy: to !== "/" && to !== TEAM_PATH }) &&
                  (!project || atPlatform)
                }
                tooltip={name}
              >
                {/* A row of the root's that is the platform project's screen
                    selects that project (D42); every other row keeps the
                    selection, which `_authed` retains. */}
                <Link to={to} search={project ? { project } : undefined} title={name}>
                  <Icon aria-hidden />
                  {/* Cut short itself: with the arrow after it, it is no
                      longer the button's last child, which is what the
                      button truncates. */}
                  <span className="truncate">{name}</span>
                  {opensList(view, to) && (
                    // The account row's arrow in the footer, which opens a menu
                    // as this row opens a list. Not drawn in the rail.
                    <ChevronRight
                      aria-hidden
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

/**
 * How deep each list sits: Projects' and a project's are where the console
 * starts; both Settings' and Events' open from a row of one (D29, D30, D40),
 * and a team's from a row of the Teams screen.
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
 * level down (Events and Settings in a project's list, Settings in the
 * account's), rather than opening a screen beside it. Such a row carries an
 * arrow, so the swap is no surprise. A row of the list it is already in (Settings' Profile) does
 * not: the rule is the depth, so a new list needs no change here.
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
 * list's name, and the way back up to the list it came from (D29, D30). It is
 * a row of the left nav, which is how the console moves up (D13). In the icon
 * rail it is the chevron alone.
 */
function ListHeading({
  name,
  to,
  back,
}: {
  name: string;
  to: "/" | "/teams";
  /** Where the row leads, as a sentence ends: "Back to Projects". */
  back: string;
}) {
  return (
    <SidebarMenuItem>
      <SidebarMenuButton asChild tooltip={`Back to ${back}`} className="font-medium">
        {/* The name keeps the visible label and says where the row leads. */}
        <Link to={to} aria-label={`${name}: back to ${back}`}>
          <ChevronLeft aria-hidden />
          <span className="truncate">{name}</span>
        </Link>
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}

/**
 * The top bar: the way from the root down to the project, and the team on a
 * team's page (D44). 56px and ruled underneath, level with the sidebar's brand
 * header. Search and the collapse toggle live in the sidebar and the theme in
 * the account menu, so the bar carries none of them.
 */
function ContextBar({ userId }: { userId?: string }) {
  // The root's screens are those drawn for the platform project (D42): the
  // bar names the root on them. Everywhere else it names the selected
  // project.
  const root = usePlatformSelected();
  // The person's profile and the account's Settings pages are above every
  // project (D93): the bar names them and offers no project to switch, though
  // the URL keeps the one the person came from for the way back.
  const matchRoute = useMatchRoute();
  const account =
    !!matchRoute({ to: ACCOUNT_PATH, fuzzy: true }) ||
    !!matchRoute({ to: SETTINGS_PATH, fuzzy: true });
  return (
    <div className={TOP_BAR}>
      {account ? (
        <p className="mx-auto truncate text-sm font-medium text-foreground">{ACCOUNT_SETTINGS}</p>
      ) : (
        // The signed-in person, whose recent projects the switcher keeps.
        <ContextSwitcher userId={userId} root={root} />
      )}
    </div>
  );
}

/** What the bar and the list's heading say on the profile and the account's Settings pages. */
const ACCOUNT_SETTINGS = "Account settings";

/** 56px, ruled underneath, level with the sidebar's brand header. */
const TOP_BAR =
  "sticky top-0 z-10 flex h-14 shrink-0 items-center gap-4 border-b border-border bg-background px-2 md:px-4";
