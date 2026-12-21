import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { server } from "@/test/msw";

import { search } from "./api";

const SEARCH = "*/api/v1/platform/search";

function team(id: string, projectId: string) {
  return { type: "team", id, project_id: projectId, title: id };
}

function answer(results: unknown[], extra: Record<string, unknown> = {}) {
  return {
    results,
    incomplete_types: [],
    more_projects: false,
    searched_project_ids: [],
    other_cell_project_ids: [],
    ...extra,
  };
}

/**
 * The platform's answer without `project_id`, and each named project's answer
 * from its cell; `asked` collects the projects named.
 */
function searches(
  platform: Record<string, unknown>,
  cell: (projectId: string) => Response,
  asked: string[] = [],
) {
  server.use(
    http.post(SEARCH, ({ request }) => {
      const named = new URL(request.url).searchParams.get("project_id");
      if (named === null) {
        return HttpResponse.json(platform);
      }
      asked.push(named);
      return cell(named);
    }),
  );
}

describe("search across projects", () => {
  it("adds the matches of the projects another cell holds, searched by naming them", async () => {
    const asked: string[] = [];
    searches(
      answer([team("team_eu", "proj_eu1_a")], {
        incomplete_types: ["team"],
        other_cell_project_ids: ["proj_us1_b"],
      }),
      () => {
        return HttpResponse.json(answer([team("team_us", "proj_us1_b")]));
      },
      asked,
    );

    const found = await search(undefined, "team", ["team"], 5);

    expect(asked).toEqual(["proj_us1_b"]);
    expect(
      found.hits.map((hit) => {
        return hit.id;
      }),
    ).toEqual(["team_eu", "team_us"]);
    expect(found.incomplete).toEqual([]);
  });

  it("keeps at most the limit of a type, and says the type has more", async () => {
    searches(
      answer([team("team_1", "proj_eu1_a")], {
        incomplete_types: ["team"],
        other_cell_project_ids: ["proj_us1_b"],
      }),
      () => {
        return HttpResponse.json(
          answer([team("team_2", "proj_us1_b"), team("team_3", "proj_us1_b")]),
        );
      },
    );

    const found = await search(undefined, "team", ["team"], 2);

    expect(found.hits).toHaveLength(2);
    expect(found.incomplete).toEqual(["team"]);
  });

  it("says a type is incomplete when a cell cannot answer", async () => {
    searches(
      answer([team("team_eu", "proj_eu1_a")], {
        incomplete_types: ["team"],
        other_cell_project_ids: ["proj_us1_b"],
      }),
      () => {
        return HttpResponse.json({ code: "internal", message: "down" }, { status: 503 });
      },
    );

    const found = await search(undefined, "team", ["team"], 5);

    expect(
      found.hits.map((hit) => {
        return hit.id;
      }),
    ).toEqual(["team_eu"]);
    expect(found.incomplete).toEqual(["team"]);
  });

  it("asks no cell when the platform holds every project", async () => {
    const asked: string[] = [];
    searches(
      answer([team("team_eu", "proj_eu1_a")]),
      () => {
        return HttpResponse.json(answer([]));
      },
      asked,
    );

    const found = await search(undefined, "team", ["team"], 5);

    expect(found.hits).toHaveLength(1);
    expect(asked).toEqual([]);
  });
});
