import { operations } from "@zitadel/api/generated/operations";
import { describe, expect, it } from "vitest";

import { selfReadOperations } from "../../resources/me.js";
import { projectScopedReads } from "../../resources/self-reads.js";

describe("projectScopedReads", () => {
  it("names exactly the self reads whose operation takes a project_id", () => {
    const takesProject = selfReadOperations.filter((id) => {
      return operations
        .find((entry) => entry.id === id)
        ?.parameters.some((parameter) => parameter.name === "project_id");
    });

    expect([...projectScopedReads].sort()).toEqual([...takesProject].sort());
  });
});
