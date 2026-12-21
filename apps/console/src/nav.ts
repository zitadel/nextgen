/**
 * Navigation metadata for the sidebar.
 *
 * Built routes attach their entry via `staticData` (Console ADR 0001) so the
 * sidebar stays in sync with the route tree — every row in the sidebar is a
 * screen that exists.
 */
import type { ComponentType } from "react";

/** A sidebar glyph. Lucide icons satisfy this. */
export type NavIcon = ComponentType<{
  size?: number | string;
  strokeWidth?: number | string;
  className?: string;
  "aria-hidden"?: boolean;
}>;

/**
 * Which sidebar list an entry belongs to. The shell renders one list at a
 * time from the same route tree, so an entry has to say which: `portal` is
 * the selected project's screens, `account` what sits above every project
 * (Projects, and Settings; the sidebar lists the project's among them,
 * `accountListItems`), `settings` the pages of Account settings (the person's
 * profile, what an add-on adds beside it; the sidebar lists the platform
 * project's own Settings pages among them, `useSettingsListItems`). `project-settings` is the pages the selected project's own
 * Settings opens (General, Members, D40), which differ from the root's.
 *
 * `events` is the list Events opens, in place of the project's (D30). No route
 * belongs to it: its rows are the views and filters of one screen, which the
 * events feature draws (`EventViewPicker`, `EventFilters`).
 *
 * `team` is the pages an open team lists (Users, Team settings; Console ADR
 * 0005 §2). Their paths carry the team's id, which a row keeps from the URL.
 */
export type NavView = "portal" | "account" | "settings" | "project-settings" | "events" | "team";

export interface NavMeta {
  /** Sidebar label. */
  label: string;
  /** Which sidebar this entry belongs to. Defaults to the portal list. */
  view?: NavView;
  /** Sort order in the sidebar, which is one level. */
  order: number;
  /** Sidebar glyph (matches the design system's Lucide icon set). */
  icon: NavIcon;
  /** An Account settings page that is a row of the account menu too. */
  accountMenu?: boolean;
}

declare module "@tanstack/react-router" {
  interface StaticDataRouteOption {
    nav?: NavMeta;
  }
}
