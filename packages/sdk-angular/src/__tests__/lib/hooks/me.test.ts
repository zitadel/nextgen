import { describe, expect, it } from "vitest";

import * as sdk from "../../../public-api";

const NAMES = [
  "injectMyProfile",
  "injectMyUserSchema",
  "injectMySessionDetails",
  "injectMySessions",
  "injectMyPasskeys",
  "injectMyIdentityLinks",
  "injectMyConsents",
  "injectMyPasswordState",
  "injectMyAccessTokens",
  "injectMyTeams",
  "injectMyProjects",
] as const;

describe("self-scoped hooks", () => {
  it.each(NAMES)("exports %s as a function", (name) => {
    expect(typeof sdk[name]).toBe("function");
  });
});
