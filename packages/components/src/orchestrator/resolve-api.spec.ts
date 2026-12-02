import { describe, expect, it } from "vitest";

import { resolveApi } from "./resolve-api.js";

describe("resolveApi()", () => {
  it("takes the publishable key from the declarative attributes as the project's bearer", () => {
    const { project } = resolveApi(
      undefined,
      {
        projectId: "demo-project",
        proxyPath: "/__nextgen",
        url: "",
        publishableKey: "pk_test_123",
      },
      "<zitadel-login>",
    );

    expect(project).toMatchObject({ projectId: "demo-project", publishableKey: "pk_test_123" });
  });

  it("names the element when no project is configured by any source", () => {
    expect(() =>
      resolveApi(
        undefined,
        { projectId: "", proxyPath: "", url: "", publishableKey: "" },
        "<zitadel-login>",
      ),
    ).toThrow("<zitadel-login> requires a configured project");
  });
});
