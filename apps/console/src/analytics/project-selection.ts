import type { AnyRouter } from "@tanstack/react-router";

import { getPlatformProjectId } from "@/runtime/runtime";

import { pageView } from "./page-views";
import { type AnalyticsProperties, sendEvent } from "./send";

/**
 * The search parameter that holds the selected project, as the signed-in
 * layout keeps it (`PROJECT_SCOPE_PARAM` in features/projects/project-scope.ts,
 * which this layer cannot import; `project-selection.spec.ts` holds the two
 * to one value).
 */
export const PROJECT_PARAM = "project";

type Seen = { page: string; signedIn: boolean; project: string | undefined };

/**
 * Sends `selected_project` when the person moves from one signed-in page to
 * another that holds a different project (Console ADR 0008): the switcher,
 * the Projects list, search and a link all select one that way, and all
 * count. `page` is the page they chose it on. The project's id and name are
 * never sent.
 *
 * The project a page was opened with is not a choice made here, so the first
 * page sends nothing, and neither does the page after signing in. Going up to
 * the root's own screens selects the platform project or none, which is
 * leaving a project rather than choosing one.
 *
 * @returns Stops the reporting.
 */
export function watchProjectSelection(
  router: AnyRouter,
  send: (event: string, properties: AnalyticsProperties) => void = sendEvent,
): () => void {
  let last: Seen | undefined;
  return router.subscribe("onResolved", () => {
    const now = seen(router);
    const chosen =
      last?.signedIn &&
      now.signedIn &&
      now.project !== undefined &&
      now.project !== last.project &&
      now.project !== getPlatformProjectId();
    if (last && chosen) send("selected_project", { page: last.page });
    last = now;
  });
}

function seen(router: AnyRouter): Seen {
  const project: unknown = (router.state.location.search as Record<string, unknown>)[PROJECT_PARAM];
  return {
    page: pageView(router).page,
    signedIn: router.state.matches.some(
      (match) => match.routeId === "/_authed" && match.status === "success",
    ),
    project: typeof project === "string" && project !== "" ? project : undefined,
  };
}
