import { describe, expect, it } from "vitest";

import * as sdk from "../../../lib/index.js";

describe("self-scoped resource hooks", () => {
  it.each([
    "useMyProfile",
    "useMyUserSchema",
    "useMySessionDetails",
    "useMySessions",
    "useMyPasskeys",
    "useMyIdentityLinks",
    "useMyConsents",
    "useMyPasswordState",
    "useMyAccessTokens",
    "useMyTeams",
    "useMyProjects",
  ])("exports %s as a function", (name) => {
    expect(typeof (sdk as Record<string, unknown>)[name]).toBe("function");
  });
});
