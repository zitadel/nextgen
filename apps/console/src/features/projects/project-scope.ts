import { type SearchMiddleware, useRouter, useSearch } from "@tanstack/react-router";
import { HttpForbiddenError, HttpNotFoundError } from "@zitadel/api/runtime/fetch";

import { api } from "@/api/zitadel";
import { knownPlatformAccess } from "@/features/platform/access";
import { useAsync } from "@/hooks/use-async";
import { getPlatformProjectId } from "@/runtime/runtime";

import { toProjectRef } from "./model";
import { listMyProjectsCached, useMyProjects } from "./my-projects";
import { forgetRecentProject, readRecentProjects } from "./recent-projects";

/**
 * The console's selected project (Console ADR 0004 §§1, 5–6).
 *
 * The Console signs into one project and manages others: "customer projects
 * remain ordinary protected resources selected after sign-in". The selection
 * lives in the URL as `?project=<id>` on the `_authed` layout, retained across
 * every navigation (`retainSearchParams` in `routes/_authed.tsx`), so it
 * survives a refresh and a shared link, and the route stays the one source the
 * shell and the screens read from (Console ADR 0001).
 *
 * Any screen opened without a selection gets the default one from the `_authed`
 * guard (`resolveDefaultProjectScope`). Screens that act on one project declare
 * `staticData.scope: "project"`: with no default to fill in, the guard sends
 * such a screen to Projects with the requested location in `?next=`
 * (`useSelectProjectTarget`), which asks for a project before going on there.
 * The sidebar lists it either way (`use-nav-items.ts`, D22).
 *
 * No `?project=` is the root (D44). For someone who may act on the reserved
 * platform project, the root is that project (D42), so `/users` is the
 * platform's Users: `validateProjectScopeSearch` fills it in, and
 * `leavePlatformOutOfUrl` keeps it out of every URL the console builds. A
 * customer's project is always named, `/users?project=proj_…`.
 */

/** The search param that carries the selected project id. */
export const PROJECT_SCOPE_PARAM = "project";

/** What a route declares to say it acts on the selected project. */
export type RouteScope = "project";

export interface ProjectScopeSearch {
  project?: string;
}

/**
 * The selected project, named for the chrome (the project pill, search's
 * headings): from the person's first page of projects when it is there, and
 * otherwise by `GET /projects/{id}`, since a project found by searching, or
 * named by a shared link's `?project=`, is often past that page. `name` is
 * `undefined` until that read answers, and stays so if it is refused.
 * `undefined` while nothing is selected or the first page is loading.
 */
export function useSelectedProject(): SelectedProject | undefined {
  const selected = useProjectScope();
  const mine = useMyProjects();
  const listed = selected ? mine?.projects.find((project) => project.id === selected) : undefined;
  const missing = selected !== undefined && mine !== undefined && listed === undefined;
  // Tagged with the id it answers for, a refusal too: a re-read keeps the last
  // answer until the next lands, and that must not name another project.
  const read = useAsync(
    missing && selected
      ? () =>
          api.getProject(selected).then(
            (project): SelectedProject => ({ ...toProjectRef(project), id: selected }),
            (cause: unknown): SelectedProject => {
              if (isRefusal(cause)) return { id: selected, name: undefined, refused: true };
              throw cause;
            },
          )
      : null,
    undefined,
    [missing, selected],
  );

  if (listed) return listed;
  if (!missing || !selected) return undefined;
  return read?.id === selected ? read : { id: selected, name: undefined };
}

/** The selected project, as {@link useSelectedProject} names it. */
export interface SelectedProject {
  id: string;
  /** `undefined` until the project is read, and for good once that is refused. */
  name: string | undefined;
  host?: string;
  /** Reading it was refused: the project is gone, or the person may not see it. */
  refused?: boolean;
}

/** A read refused for good: no such project (404), or not this person's to see (403). */
function isRefusal(cause: unknown): boolean {
  return cause instanceof HttpForbiddenError || cause instanceof HttpNotFoundError;
}

/**
 * Whether a route path is one of the root's own screens, above every project
 * (D44): Projects, Settings with its pages, and the person's profile. They
 * hold the root as the selection, never a project: the platform project for
 * someone who may act on it (D42), and none for anyone else. The `_authed`
 * guard makes it so, whatever the link carried.
 */
export function isRootPath(path: string): boolean {
  return (
    path === "/projects" ||
    path === "/account" ||
    path === "/settings" ||
    path.startsWith("/settings/")
  );
}

/**
 * `validateSearch` for the `_authed` layout: the id `?project=` names, else
 * the root (D44): the reserved platform project for someone the last read
 * said may act on it (`knownPlatformAccess`), and nothing for anyone else.
 * Before that first read nothing is filled in; the `_authed` guard reads it
 * and loads the same URL again.
 */
export function validateProjectScopeSearch(search: Record<string, unknown>): ProjectScopeSearch {
  const project = search[PROJECT_SCOPE_PARAM];
  if (typeof project === "string" && project.trim() !== "") return { project: project.trim() };
  const root = knownPlatformAccess();
  return root ? { project: root } : {};
}

/**
 * A search middleware that leaves the reserved platform project out of every
 * URL the console builds (D44): it is the root, which no `?project=` stands
 * for, so the platform's Users is `/users`, never `/users?project=…`. It
 * wraps the one that retains `?project=`, so a retained root is left out too.
 */
export const leavePlatformOutOfUrl: SearchMiddleware<ProjectScopeSearch> = ({ search, next }) => {
  const result = next(search);
  const platform = getPlatformProjectId();
  if (!platform || result.project !== platform) return result;
  const { project: _platform, ...rest } = result;
  return rest;
};

/**
 * Whether a URL's own `?project=` names the reserved platform project, the
 * console's root (D42). The root is never named in a URL (D44), so the
 * `_authed` guard takes it out: for someone who may act on the project the
 * screen stays the root's, and for anyone else it goes on without it.
 */
export function selectsPlatformProject(search: Record<string, unknown>): boolean {
  const platform = getPlatformProjectId();
  const project = search[PROJECT_SCOPE_PARAM];
  return !!platform && typeof project === "string" && project.trim() === platform;
}

/**
 * The project to select when a screen is opened without one, or `undefined`
 * when the person has to choose.
 *
 * Only a project the person can act on is ever chosen for them — one
 * `GET /users/me/projects` lists — because the session authorizes every
 * management call through their grants on it (#1300). Standalone optimises for
 * one project (ADR 0004 §6), so their only project is selected. With several,
 * it is the one `userId` opened last in this browser that they can still act
 * on: listed on the first page, or, while more pages follow, read. With none
 * of those, nothing is selected, and scoped screens go to Projects, which
 * lists the choice or says there is none. One listed project is not the only
 * one while more pages follow.
 *
 * The sign-in project (`getConsoleProjectId()`) is deliberately not a
 * fallback. It is the platform project on a deployment that bootstraps one,
 * and selecting a project without a grant on it only turns every screen into
 * an authorization error. A failed read selects nothing for the same reason.
 */
export async function resolveDefaultProjectScope(userId?: string): Promise<string | undefined> {
  let page: Awaited<ReturnType<typeof listMyProjectsCached>>;
  try {
    page = await listMyProjectsCached();
  } catch {
    return undefined;
  }
  const { projects } = page;
  if (projects.length === 1 && !page.next_page_token) return projects[0]?.id;
  if (!userId) return undefined;
  for (const recent of readRecentProjects(userId)) {
    if (projects.some((project) => project.id === recent.id)) return recent.id;
    if (!page.next_page_token) continue;
    try {
      await api.getProject(recent.id);
      return recent.id;
    } catch (cause) {
      // Unknown whether it is still theirs: choose nothing over an older one.
      if (!isRefusal(cause)) return undefined;
      // Gone, or no longer theirs: never offered again.
      forgetRecentProject(userId, recent.id);
    }
  }
  return undefined;
}

/**
 * Where selecting a project goes: back to the screen the `_authed` guard sent
 * to Projects for want of a selection (`?next=` on `/projects`), now with the
 * project selected, or else the console's landing for that project. So a
 * shared link opened with several projects to choose from still ends where it
 * pointed once one is chosen.
 */
export function useSelectProjectTarget(): (project: string) => {
  to: "/";
  search: Record<string, unknown>;
} {
  const router = useRouter();
  const next = useSearch({ strict: false, select: (search) => search.next });
  return (project) => {
    if (!next) return { to: "/", search: { project } };
    const url = new URL(next, "http://console.invalid");
    const search = router.options.parseSearch(url.search) as Record<string, unknown>;
    // `next` is router-relative and sanitized on the way in (`sanitizeNextPath`).
    return { to: url.pathname as "/", search: { ...search, project } };
  };
}

/** The selected project id, or `undefined` when none is selected. */
export function useProjectScope(): string | undefined {
  return useSearch({ strict: false, select: (search) => search.project });
}

/**
 * Whether the selected project is the reserved platform project: the screen
 * is one of the root's (D42), drawn for that project like any project's, and
 * the chrome around it is the root's (its sidebar, its pill).
 */
export function usePlatformSelected(): boolean {
  const platform = getPlatformProjectId();
  return useProjectScope() === platform && platform !== undefined;
}

/**
 * The selected project id on a screen that declared `scope: "project"`. The
 * `_authed` guard never renders such a screen without one, so an empty value
 * here is a routing mistake and fails loudly rather than querying `""`.
 */
export function useRequiredProjectScope(): string {
  return requireProjectScope(useProjectScope());
}

/** Loader-side counterpart of {@link useRequiredProjectScope}. */
export function requireProjectScope(project: string | undefined): string {
  if (!project) throw new Error("No project selected for a project-scoped screen");
  return project;
}

/** `loaderDeps` for a scoped list: reload when the selection changes. */
export function projectScopeDeps({ search }: { search: ProjectScopeSearch }): {
  project: string | undefined;
} {
  return { project: search.project };
}

declare module "@tanstack/react-router" {
  interface StaticDataRouteOption {
    /** Set on screens that act on the selected project. */
    scope?: RouteScope;
  }
}
