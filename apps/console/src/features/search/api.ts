import { api } from "@/api/zitadel";
import { getPlatformProjectId } from "@/runtime/runtime";

import type { SearchAnswer, SearchHit, SearchResultType } from "./model";

/** What one search request answered, as the console reads it. */
interface Found {
  hits: SearchHit[];
  incomplete: SearchResultType[];
}

/**
 * Up to `limit` of each of `types` that match `query`, best match first (root
 * ADR 087): in `projectId`, at the project's own path (`searchProject`), which
 * reaches the project's cell (ADR 103 §8); or with none, from
 * `POST /platform/search`, in the projects the person can act on, the newest
 * ten of them (`moreProjects` says there are more). The platform reads only
 * the projects of its own cell: those of another cell it names, and each is
 * searched at its own path, which reaches its cell, and its matches added to
 * the platform's. The platform project has no project paths, so it is
 * searched by name there. Each hit says which project it is in. The server
 * matches and ranks; a caller only names what it wants to hear about.
 */
export async function search(
  projectId: string | undefined,
  query: string,
  types: readonly SearchResultType[],
  limit: number,
): Promise<SearchAnswer> {
  const body = { query, types: [...types], limit_per_type: limit };
  if (projectId && projectId !== getPlatformProjectId()) {
    const found = await api.searchProject(projectId, body);
    return { term: query, ...read(found), moreProjects: found.more_projects };
  }
  const found = await api.search(body, projectId ? { project_id: projectId } : undefined);
  const elsewhere = found.other_cell_project_ids ?? [];
  const own = read(found);
  if (elsewhere.length === 0) {
    return { term: query, ...own, moreProjects: found.more_projects };
  }
  const answers = await Promise.allSettled(
    elsewhere.map((id) => {
      return api.searchProject(id, body);
    }),
  );
  // The platform marks every type incomplete while another cell holds some
  // of the projects; with each of them read, a type is incomplete when one
  // of the answers says so, or a cell could not answer.
  const incomplete = new Set<SearchResultType>(found.more_projects ? types : []);
  const hits = [...own.hits];
  for (const answer of answers) {
    if (answer.status === "rejected") {
      types.forEach((type) => {
        incomplete.add(type);
      });
      continue;
    }
    const cell = read(answer.value);
    hits.push(...cell.hits);
    cell.incomplete.forEach((type) => {
      incomplete.add(type);
    });
  }
  return {
    term: query,
    hits: atMost(hits, limit, incomplete),
    incomplete: types.filter((type) => {
      return incomplete.has(type);
    }),
    moreProjects: found.more_projects,
  };
}

/**
 * The hits and incomplete types of one answer.
 *
 * @param found - The answer.
 * @param found.results - Its matches, best first.
 * @param found.incomplete_types - The types it holds only some matches of.
 * @returns The console's reading of it.
 */
function read(found: {
  results: readonly {
    type: SearchResultType;
    id: string;
    project_id: string;
    title: string;
    subtitle?: string;
  }[];
  incomplete_types: readonly SearchResultType[];
}): Found {
  return {
    hits: found.results.map(({ type, id, project_id, title, subtitle }) => {
      return { type, id, projectId: project_id, title, subtitle };
    }),
    incomplete: [...found.incomplete_types],
  };
}

/**
 * The first `limit` hits of each type, in their order; a type cut short is
 * added to `incomplete`.
 *
 * @param hits - The hits, the platform's first, then each cell's.
 * @param limit - How many of a type to keep.
 * @param incomplete - The types with more matches than the answer holds.
 * @returns The hits kept.
 */
function atMost(hits: readonly SearchHit[], limit: number, incomplete: Set<SearchResultType>) {
  const kept = new Map<SearchResultType, number>();
  return hits.filter((hit) => {
    const count = kept.get(hit.type) ?? 0;
    if (count >= limit) {
      incomplete.add(hit.type);
      return false;
    }
    kept.set(hit.type, count + 1);
    return true;
  });
}
