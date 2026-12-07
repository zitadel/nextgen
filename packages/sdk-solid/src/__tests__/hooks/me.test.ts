import { describe, expect, it } from "vitest";

import * as sdk from "../../index";

describe("self-scoped resource hooks", () => {
  it.each([
    "createMyProfile",
    "createMyUserSchema",
    "createMySessionDetails",
    "createMySessions",
    "createMyPasskeys",
    "createMyIdentityLinks",
    "createMyConsents",
    "createMyPasswordState",
    "createMyAccessTokens",
    "createMyTeams",
    "createMyProjects",
  ])("exports %s as a function", (name) => {
    expect(typeof sdk[name as keyof typeof sdk]).toBe("function");
  });
});
