import { api } from "@/api/zitadel";
import { useAsync } from "@/hooks/use-async";
import { TYPING_PAUSE_MS, useDebounced } from "@/hooks/use-debounced";
import { LIST_PAGE_SIZE } from "@/lib/paging";
import { sessionCached, sessionKept } from "@/lib/session-cache";
import { getPlatformProjectId } from "@/runtime/runtime";

import { type ProjectRef, toProjectRef } from "./model";

/**
 * Every list of the person's projects leaves out the reserved platform project
 * (D42): the console draws it at the root and never offers it as a project.
 * The server excludes it only where the deployment has one, so a pinned
 * ordinary project stays listed.
 */
const CUSTOMER_PROJECTS = { exclude_platform: true } as const;

/**
 * The list's order, by creation time rather than by id: an id says nothing
 * about when a project was made (root ADR 047).
 */
const NEWEST_FIRST = "desc";

/**
 * `GET /platform/me/projects` with the platform project left in: the one read
 * a landing makes of the person's projects, the newest first page. It answers the `_authed` guard's
 * default selection, the project switcher, the Projects screen's first page
 * (`startProjectsFirstPage`) and whether the person may act on the platform
 * (`readPlatformAccess`), which is the platform project being listed.
 */
export const listMyProjectsWithPlatform = sessionCached(
  () => api.listMyProjects({ limit: LIST_PAGE_SIZE, order: NEWEST_FIRST }),
  15_000,
);

/**
 * The person's first page of projects without the platform's own (D42), from
 * {@link listMyProjectsWithPlatform}: shared by the `_authed` guard and the
 * project switcher. The Projects screen pages the list itself.
 */
export async function listMyProjectsCached(): Promise<
  Awaited<ReturnType<typeof listMyProjectsWithPlatform>>
> {
  const page = await listMyProjectsWithPlatform();
  const platform = getPlatformProjectId();
  if (!platform) return page;
  return { ...page, projects: page.projects.filter((project) => project.id !== platform) };
}

/**
 * The person's projects for chrome (the switcher, search), from
 * `GET /users/me/projects` (ADR 053 §6): their own and the ones granted to
 * them. `POST /projects/query` cannot serve this — it is pinned to the
 * credential's home project. One page, shared with the `_authed` guard's
 * default-selection read; the Projects screen pages the full set. `more` says
 * the page is not all of them, so the rest are found by searching
 * (`searchMyProjects`), never by filtering this page.
 * `undefined` while loading, no projects when there are none or the read
 * failed: the chrome degrades rather than blocking a screen behind a boundary.
 */
export function useMyProjects(): { projects: ProjectRef[]; more: boolean } | undefined {
  return useAsync(readMyProjects, { projects: [], more: false }, []);
}

function readMyProjects(): Promise<{ projects: ProjectRef[]; more: boolean }> {
  return listMyProjectsCached().then((page) => ({
    projects: page.projects.map(toProjectRef),
    more: Boolean(page.next_page_token),
  }));
}

/**
 * Up to `limit` of the person's projects whose name contains `nameContains`,
 * ignoring case. The server matches them together with the grants
 * (`name_contains`), so a search reaches every project the person can act on,
 * however many there are, rather than the one page the chrome holds.
 */
export async function searchMyProjects(nameContains: string, limit: number): Promise<ProjectRef[]> {
  const page = await api.listMyProjects({
    name_contains: nameContains,
    limit,
    ...CUSTOMER_PROJECTS,
  });
  return page.projects.map(toProjectRef);
}

/** Projects a search field found, and the term they answer. */
export interface ProjectMatches {
  term: string;
  projects: ProjectRef[];
}

/**
 * The project search behind the chrome's fields (the switcher, ⌘K). Once
 * typing pauses, up to `limit` of the server's matches for `query`
 * (`searchMyProjects`). With nothing typed it reads nothing and holds none:
 * a field opens on `useMyProjects` instead. An answer stays until the next
 * one lands, so a list never empties between keystrokes, and `term` says
 * which search it answers. A failed search finds nothing. `undefined` until
 * the first answer.
 */
export function useProjectSearch(query: string, limit: number): ProjectMatches | undefined {
  const trimmed = query.trim();
  const term = useDebounced(trimmed, trimmed ? TYPING_PAUSE_MS : 0);
  return useAsync(
    term ? () => searchMyProjects(term, limit).then((projects) => ({ term, projects })) : null,
    { term, projects: [] },
    [term, limit],
  );
}

/**
 * One page of the Projects screen's list: the projects the signed-in person
 * can act on (root ADR 053 §6), newest first, narrowed to the names that
 * contain `q`. Read with the session cookie, not `POST /projects/query`, which
 * the server pins to the calling credential's one home project (#1237).
 *
 * The first page, or the one after `pageToken`, which must come from a page
 * of the same `q`: a token answers one question, and asking another with it is
 * not a narrower list but a meaningless one, or a refused one.
 */
export async function listProjectsPage(q: string | undefined, pageToken?: string) {
  const page = await api.listMyProjects({
    limit: LIST_PAGE_SIZE,
    page_token: pageToken,
    order: NEWEST_FIRST,
    name_contains: q,
    ...CUSTOMER_PROJECTS,
  });
  return { projects: page.projects, nextPageToken: page.next_page_token ?? undefined, q };
}

/** How long a first page started ahead of the Projects screen is still its answer. */
const AHEAD_MS = 10_000;

/** The list's first page, read ahead of the screen and handed over once. */
const ahead = sessionKept((): { page?: ReturnType<typeof listProjectsPage>; at: number } => ({
  at: 0,
}));

/**
 * Starts the Projects screen's first page before its loader runs: on a landing
 * the `_authed` guard knows it is going there a round trip before the loader
 * does (`startLandingReads`).
 */
export function startProjectsFirstPage(): void {
  const state = ahead();
  state.page = firstPageFromShared();
  state.at = Date.now();
  // Whoever takes it meets a failure; one nobody takes is not an error.
  state.page.catch(() => undefined);
}

/**
 * The list's first page from the landing's shared read, which asks for the
 * same page, when that read holds every project; otherwise a read of its own,
 * since the shared read's page token continues a list with the platform
 * project in it. Most people have fewer projects than a page, so a landing
 * reads them once rather than twice.
 */
async function firstPageFromShared(): ReturnType<typeof listProjectsPage> {
  const all = await listMyProjectsCached().catch(() => undefined);
  if (!all || all.next_page_token) return listProjectsPage(undefined);
  return { projects: all.projects, nextPageToken: undefined, q: undefined };
}

/**
 * The Projects screen's load: the page {@link startProjectsFirstPage} started,
 * when there is one and nothing is searched for, and otherwise a read of its
 * own. A page read ahead answers one load and is then gone, so the list after
 * a create or a delete is never an earlier one.
 */
export function loadProjectsPage(q: string | undefined): ReturnType<typeof listProjectsPage> {
  const state = ahead();
  const page = state.page;
  state.page = undefined;
  if (page && !q && Date.now() - state.at < AHEAD_MS) return page;
  return listProjectsPage(q);
}
