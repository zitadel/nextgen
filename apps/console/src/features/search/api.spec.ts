import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";

import { server } from "@/test/msw";

import { search } from "./api";

const PLATFORM_SEARCH = "*/api/v1/platform/search";
const PROJECT_SEARCH = "*/api/v1/projects/:project_id/search";

function team(id: string, projectId: string) {
  return { type: "team", id, project_id: projectId, title: id };
}

describe("search across projects", () => {
  it("adds the matches of the projects another cell holds, searched at their own paths", async () => {
    const asked: string[] = [];
    server.use(
      http.post(PLATFORM_SEARCH, () => {
        return HttpResponse.json({
          results: [team("team_eu", "proj_eu1_a")],
          incomplete_types: ["team"],
          more_projects: false,
          searched_project_ids: ["proj_eu1_a"],
          other_cell_project_ids: ["proj_us1_b"],
        });
      }),
      http.post(PROJECT_SEARCH, ({ params }) => {
        asked.push(String(params.project_id));
        return HttpResponse.json({
          results: [team("team_us", "proj_us1_b")],
          incomplete_types: [],
          more_projects: false,
          searched_project_ids: ["proj_us1_b"],
          other_cell_project_ids: [],
        });
      }),
    );

    const answer = await search(undefined, "team", ["team"], 5);

    expect(asked).toEqual(["proj_us1_b"]);
    expect(
      answer.hits.map((hit) => {
        return hit.id;
      }),
    ).toEqual(["team_eu", "team_us"]);
    expect(answer.incomplete).toEqual([]);
  });

  it("keeps at most the limit of a type, and says the type has more", async () => {
    server.use(
      http.post(PLATFORM_SEARCH, () => {
        return HttpResponse.json({
          results: [team("team_1", "proj_eu1_a")],
          incomplete_types: ["team"],
          more_projects: false,
          searched_project_ids: ["proj_eu1_a"],
          other_cell_project_ids: ["proj_us1_b"],
        });
      }),
      http.post(PROJECT_SEARCH, () => {
        return HttpResponse.json({
          results: [team("team_2", "proj_us1_b"), team("team_3", "proj_us1_b")],
          incomplete_types: [],
          more_projects: false,
          searched_project_ids: ["proj_us1_b"],
          other_cell_project_ids: [],
        });
      }),
    );

    const answer = await search(undefined, "team", ["team"], 2);

    expect(answer.hits).toHaveLength(2);
    expect(answer.incomplete).toEqual(["team"]);
  });

  it("says a type is incomplete when a cell cannot answer", async () => {
    server.use(
      http.post(PLATFORM_SEARCH, () => {
        return HttpResponse.json({
          results: [team("team_eu", "proj_eu1_a")],
          incomplete_types: ["team"],
          more_projects: false,
          searched_project_ids: ["proj_eu1_a"],
          other_cell_project_ids: ["proj_us1_b"],
        });
      }),
      http.post(PROJECT_SEARCH, () => {
        return HttpResponse.json({ code: "internal", message: "down" }, { status: 503 });
      }),
    );

    const answer = await search(undefined, "team", ["team"], 5);

    expect(
      answer.hits.map((hit) => {
        return hit.id;
      }),
    ).toEqual(["team_eu"]);
    expect(answer.incomplete).toEqual(["team"]);
  });

  it("asks no cell when the platform holds every project", async () => {
    server.use(
      http.post(PLATFORM_SEARCH, () => {
        return HttpResponse.json({
          results: [team("team_eu", "proj_eu1_a")],
          incomplete_types: [],
          more_projects: false,
          searched_project_ids: ["proj_eu1_a"],
          other_cell_project_ids: [],
        });
      }),
    );

    const answer = await search(undefined, "team", ["team"], 5);

    expect(answer.hits).toHaveLength(1);
    expect(answer.incomplete).toEqual([]);
  });
});
