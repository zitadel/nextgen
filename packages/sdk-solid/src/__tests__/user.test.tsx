import { describe, expect, it } from "vitest";

import { createUser } from "../index";

describe("createUser()", () => {
  it("throws the stable code when it is called outside a root", () => {
    expect(() => createUser({ projectId: "proj-1" })).toThrow(
      expect.objectContaining({ code: "E_ZITADEL_HOOK_OUTSIDE_COMPONENT" }),
    );
  });
});
