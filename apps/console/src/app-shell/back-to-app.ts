import { useRouter, useRouterState } from "@tanstack/react-router";
import { useEffect, useRef } from "react";

import { useRootSearch } from "@/features/platform/access";

import type { NavView } from "@/nav";

import { ACCOUNT_PATH, ACCOUNT_ROW, SETTINGS_PATH } from "./user-menu";

/** Kept for the tab and the person, so a reload of Account settings still leads back. */
const key = (userId: string | undefined) => `zitadel.console.back-to-app:${userId ?? ""}`;

/**
 * Remembers the screen Account settings was opened from: the last location
 * outside it, with its search, so the project and the team come back with it.
 */
export function useRememberApp(view: NavView, userId: string | undefined) {
  const href = useRouterState({ select: (state) => state.resolvedLocation?.href });
  useEffect(() => {
    // The path as well as the list: the location resolves a render apart from
    // the list that draws it.
    if (view === "settings" || !href || isAccountSettings(href)) return;
    try {
      sessionStorage.setItem(key(userId), href);
    } catch {
      // Storage refused: Back to app leads to the landing instead.
    }
  }, [view, href, userId]);
}

function isAccountSettings(href: string): boolean {
  const { pathname } = new URL(href, "http://console.invalid");
  return [ACCOUNT_PATH, SETTINGS_PATH].some(
    (path) => pathname === path || pathname.startsWith(`${path}/`),
  );
}

/**
 * Back to app unmounts under the person's focus, as the account row did on
 * the way in: on the way out focus goes to that row, which is back.
 */
export function useReturnFocusToAccountRow(view: NavView) {
  const last = useRef(view);
  useEffect(() => {
    const left = last.current === "settings" && view !== "settings";
    last.current = view;
    if (left && document.activeElement === document.body) {
      document.querySelector<HTMLElement>(`[${ACCOUNT_ROW}]`)?.focus();
    }
  }, [view]);
}

/**
 * Where Back to app leads: the screen Account settings was opened from. Opened
 * directly, it is where the logo leads: the project the `_authed` guard picks,
 * or Projects for someone who may act on the platform project, which has no
 * Overview.
 */
export function useBackToApp(userId: string | undefined): {
  to: "/" | "/projects";
  search: Record<string, unknown>;
} {
  const router = useRouter();
  const rootSearch = useRootSearch();
  let href: string | null = null;
  try {
    href = sessionStorage.getItem(key(userId));
  } catch {
    // As above.
  }
  // Router-relative, and written only by `useRememberApp`; anything else is
  // read as the landing.
  if (!href?.startsWith("/") || href.startsWith("//")) {
    return { to: rootSearch.project ? "/projects" : "/", search: rootSearch };
  }
  const url = new URL(href, "http://console.invalid");
  return {
    to: url.pathname as "/",
    search: router.options.parseSearch(url.search) as Record<string, unknown>,
  };
}
