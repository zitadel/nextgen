import { operations } from "@zitadel/api/generated/operations";
import { describe, expect, it } from "vitest";

import { selfReadOperations } from "../../resources/me.js";
import { projectScopedReads, queryReads, selfReadArguments } from "../../resources/self-reads.js";

function readsWith(test: (parameter: { name: string; in: string }) => boolean): string[] {
  return selfReadOperations.filter((id) => {
    return operations.find((entry) => entry.id === id)?.parameters.some(test);
  });
}

describe("projectScopedReads", () => {
  it("names exactly the self reads whose path names a project", () => {
    const takesProject = readsWith((parameter) => {
      return parameter.name === "project_id" && parameter.in === "path";
    });

    expect([...projectScopedReads].sort()).toEqual([...takesProject].sort());
  });
});

describe("queryReads", () => {
  it("names exactly the self reads that take query parameters", () => {
    const takesQuery = readsWith((parameter) => parameter.in === "query");

    expect([...queryReads].sort()).toEqual([...takesQuery].sort());
  });
});

describe("selfReadArguments", () => {
  it("puts the configured project in the path when the options name none", () => {
    expect(selfReadArguments("getMyUser", undefined, "proj_a")).toEqual(["proj_a"]);
    expect(selfReadArguments("getMyUser", { project_id: null }, "proj_a")).toEqual(["proj_a"]);
  });

  it("puts the named project in the path and keeps the rest as the query", () => {
    expect(
      selfReadArguments("listMySessions", { project_id: "proj_b", limit: 5 }, "proj_a"),
    ).toEqual(["proj_b", { limit: 5 }]);
    expect(selfReadArguments("listMySessions", { project_id: "proj_b" }, "proj_a")).toEqual([
      "proj_b",
      undefined,
    ]);
  });

  it("sends a platform read's options as its query, without a project", () => {
    expect(selfReadArguments("listMyPersonalAccessTokens", { limit: 2 }, "proj_a")).toEqual([
      { limit: 2 },
    ]);
    expect(selfReadArguments("listMyPersonalAccessTokens", undefined, "proj_a")).toEqual([
      undefined,
    ]);
  });
});
