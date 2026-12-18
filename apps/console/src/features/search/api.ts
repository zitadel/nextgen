import { api } from "@/api/zitadel";
import { getPlatformProjectId } from "@/runtime/runtime";

import type { SearchAnswer, SearchResultType } from "./model";

/**
 * Up to `limit` of each of `types` that match `query`, best match first (root
 * ADR 087): in `projectId`, at the project's own path (`searchProject`), which
 * reaches the project's cell (ADR 103 §8); or with none, from
 * `POST /platform/search`, in the projects the person can act on, the newest
 * ten of them (`moreProjects` says there are more). The platform project has
 * no project paths, so it is searched by name there. Each hit says which
 * project it is in. The server matches and ranks; a caller only names what it
 * wants to hear about.
 */
export async function search(
  projectId: string | undefined,
  query: string,
  types: readonly SearchResultType[],
  limit: number,
): Promise<SearchAnswer> {
  const body = { query, types: [...types], limit_per_type: limit };
  const found =
    projectId && projectId !== getPlatformProjectId()
      ? await api.searchProject(projectId, body)
      : await api.search(body, projectId ? { project_id: projectId } : undefined);
  return {
    term: query,
    hits: found.results.map(({ type, id, project_id, title, subtitle }) => ({
      type,
      id,
      projectId: project_id,
      title,
      subtitle,
    })),
    incomplete: found.incomplete_types,
    moreProjects: found.more_projects,
  };
}
