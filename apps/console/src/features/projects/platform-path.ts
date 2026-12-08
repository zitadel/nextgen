import type { LocationRewrite } from "@tanstack/react-router";

import { getPlatformProjectId } from "@/runtime/runtime";

import { PROJECT_SCOPE_PARAM } from "./project-scope";

/**
 * The root's screens are at `/platform/...` (D42, amended 2026-12-08).
 *
 * The platform is none of the projects, so no URL names its project: the API
 * serves it at `/api/v1/platform/...` and the console draws its screens at
 * `/platform/...`, never at `?project=proj_platform`. Inside, the root is
 * still the platform project's screens, selected like any project's (D42):
 * `/platform/users` is `/users` with the platform project selected, and
 * `/platform` alone is the root's home, Projects (the root has no Overview).
 * This pair of rewrites is the only place that knows it. `input` reads the address bar,
 * `/platform/users`, as `/users?project=<platform>`; `output` writes every
 * location that selects the platform project, a link's or a navigation's, as
 * `/platform/...` with no `?project=`. Both are router-relative: the router
 * strips and adds its base path around them.
 *
 * Without a platform project (a self-hoster's only project, Console ADR 0004
 * §2) there is no root to draw, and both leave the URL alone.
 */
export const PLATFORM_PATH = "/platform";

/** The root's home: Projects (D42). */
const ROOT_HOME = "/projects";

/** Whether a `?project=` value, raw or JSON-quoted as the router writes some, names `platform`. */
function namesPlatform(value: string | null, platform: string): boolean {
  return value === platform || value === JSON.stringify(platform);
}

export const platformPathRewrite: LocationRewrite = {
  input: ({ url }) => {
    const platform = getPlatformProjectId();
    const { pathname } = url;
    if (!platform || (pathname !== PLATFORM_PATH && !pathname.startsWith(`${PLATFORM_PATH}/`))) {
      return undefined;
    }
    const below = pathname.slice(PLATFORM_PATH.length);
    url.pathname = below === "" || below === "/" ? ROOT_HOME : below;
    url.searchParams.set(PROJECT_SCOPE_PARAM, platform);
    return url;
  },
  output: ({ url }) => {
    const platform = getPlatformProjectId();
    if (!platform || !namesPlatform(url.searchParams.get(PROJECT_SCOPE_PARAM), platform)) {
      return undefined;
    }
    url.searchParams.delete(PROJECT_SCOPE_PARAM);
    url.pathname = url.pathname === "/" ? PLATFORM_PATH : `${PLATFORM_PATH}${url.pathname}`;
    return url;
  },
};
