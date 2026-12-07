import { describe, expect, it } from "vitest";

import * as sdk from "../../index";

const HOOKS = [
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
] as const;

describe("self-scoped resource hooks", () => {
  it.each(HOOKS)("%s is exported as a function", (name) => {
    expect(typeof sdk[name]).toBe("function");
  });
});
