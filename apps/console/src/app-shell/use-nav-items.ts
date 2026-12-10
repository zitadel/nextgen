import type { AnyRoute } from "@tanstack/react-router";
import { useMatch, useRouter, useSearch } from "@tanstack/react-router";
import { CircleUser } from "lucide-react";

import { usePlatformAccess } from "@/features/platform/access";
import { withoutTrailingSlash } from "@/lib/base-path";
import type { NavMeta, NavView } from "@/nav";

import { SETTINGS_PATH } from "./user-menu";

/** Route prefix of the selected project's Settings, whose pages have a list of their own (D40). */
export const PROJECT_SETTINGS_PATH = "/project";

/** Route of an open team, whose pages have a list of their own (Console ADR 0005 §2). */
export const TEAM_PATH = "/teams/$teamId";

export interface NavItem {
  /** Route path. */
  to: string;
  nav: NavMeta;
  /**
   * The project the row's screen is drawn for, where that is not the
   * selection: the reserved platform project, on a row of the root's lists
   * (D42). The row selects it.
   */
  project?: string;
}

/**
 * Builds one sidebar's list from `staticData.nav` on the route tree (Console
 * ADR 0001).
 *
 * `view` selects which list. The shell renders several from one route tree, so
 * an entry belongs to exactly one of them. The list is one level, sorted by
 * `nav.order` so the sidebar matches the design regardless of route
 * registration order.
 *
 * Screens declaring `staticData.scope: "project"` are listed whether or not a
 * project is selected (D22): without one, the `_authed` guard sends such a
 * screen to Projects to choose one first (`?next=`), and choosing one goes on
 * to it. Links need not carry the selection — the `_authed` layout retains it.
 */
export function useNavItems(view: NavView = "portal"): NavItem[] {
  const router = useRouter();

  return (Object.values(router.routesById) as AnyRoute[])
    .map((route): NavItem | undefined => {
      const nav = route.options.staticData?.nav;
      // `view` defaults to the portal list so the existing screens, none of
      // which declare one, keep their place.
      if (!nav || (nav.view ?? "portal") !== view) return undefined;
      const to = withoutTrailingSlash(route.fullPath);
      return { to, nav };
    })
    .filter((item): item is NavItem => item !== undefined)
    .sort((a, b) => a.nav.order - b.nav.order);
}

/**
 * The root's list as the sidebar draws it (D42, D93): the reserved platform
 * project's screens, for someone who may act on it, then Settings.
 *
 * The platform project is the root, so its screens are a project's own, under
 * a project's names (Overview, Teams, Users and the rest), each drawn for the
 * platform project: the row selects it (`project`). The project's Settings
 * row is left out: its pages join the root's Settings list
 * (`useSettingsListItems`). Projects is no row: the project switcher opens
 * the list of them.
 *
 * Settings opens a list (D29): with nothing in it the row would open nothing,
 * so it is left out.
 */
export function useAccountListItems(): NavItem[] {
  const account = useNavItems("account");
  const portal = useNavItems("portal");
  const settings = useSettingsListItems();
  const platform = usePlatformAccess();

  const own = platform
    ? portal
        .filter(({ to }) => to !== PROJECT_SETTINGS_PATH)
        .map((item) => ({ ...item, project: platform }))
    : [];
  return [
    ...own,
    ...(settings.length > 0 ? account.filter((item) => item.to === SETTINGS_PATH) : []),
  ];
}

/**
 * The root's Settings list (D29, D42): the platform project's own Settings
 * pages (General, Members) for someone who may act on it, each drawn for that
 * project, then what an add-on adds (the hosted cloud's Billing, Support and
 * Email).
 */
export function useSettingsListItems(): NavItem[] {
  const addon = useNavItems("settings");
  const project = useNavItems("project-settings");
  const platform = usePlatformAccess();
  return platform ? [...project.map((item) => ({ ...item, project: platform })), ...addon] : addon;
}

/** The person's profile, which the account menu opens (D42). */
export const ACCOUNT_PATH = "/account";

/**
 * The account's list as the sidebar draws it (D93), on the person's profile
 * and on every Settings page: Profile, then the root's Settings pages
 * (`useSettingsListItems`), which for a customer are what an add-on adds (the
 * hosted cloud's Billing, Support and Email). The account menu is the one way
 * in. The profile's route declares no entry of its own, so search and the
 * Settings row's landing keep to the Settings pages.
 */
export function useAccountSettingsListItems(): NavItem[] {
  const settings = useSettingsListItems();
  return [
    {
      to: ACCOUNT_PATH,
      nav: { label: "Profile", view: "settings", order: 0, icon: CircleUser },
    },
    ...settings,
  ];
}

/**
 * The entry a screen was opened from while Projects asks for a project first:
 * the one `?next=` names on Projects (`/teams?status=…` → Teams, and a screen
 * beneath an entry, `/users/usr_1`, → Users). The page names it, as the person
 * asked for that screen rather than for Projects.
 * `undefined` anywhere else, and for a `next` no entry holds.
 */
export function useRequestedNavItem(items: NavItem[]): NavItem | undefined {
  const onProjects = useMatch({ from: "/_authed/projects/", shouldThrow: false });
  const next = useSearch({ strict: false, select: (search) => search.next });
  if (!onProjects || !next) return undefined;
  // `next` is router-relative and sanitized on the way in (`sanitizeNextPath`).
  const { pathname } = new URL(next, "http://console.invalid");
  return navItemFor(items, pathname);
}

/**
 * The entry a path is, or sits beneath: `/users/usr_1` → Users. The longest
 * match, so an entry nested under another is not taken for it.
 */
export function navItemFor(items: NavItem[], path: string): NavItem | undefined {
  let match: NavItem | undefined;
  for (const item of items) {
    const { to } = item;
    if (to === "/" || (path !== to && !path.startsWith(`${to}/`))) continue;
    if (!match || to.length > match.to.length) match = item;
  }
  return match;
}
