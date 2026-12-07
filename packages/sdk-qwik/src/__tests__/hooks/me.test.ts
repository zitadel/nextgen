import { describe, expect, it } from "vitest";

import {
  useMyAccessTokens,
  useMyConsents,
  useMyIdentityLinks,
  useMyPasskeys,
  useMyPasswordState,
  useMyProfile,
  useMyProjects,
  useMySessionDetails,
  useMySessions,
  useMyTeams,
  useMyUserSchema,
} from "../../index";

describe("self-scoped resource hooks", () => {
  it.each([
    ["useMyProfile", useMyProfile],
    ["useMyUserSchema", useMyUserSchema],
    ["useMySessionDetails", useMySessionDetails],
    ["useMySessions", useMySessions],
    ["useMyPasskeys", useMyPasskeys],
    ["useMyIdentityLinks", useMyIdentityLinks],
    ["useMyConsents", useMyConsents],
    ["useMyPasswordState", useMyPasswordState],
    ["useMyAccessTokens", useMyAccessTokens],
    ["useMyTeams", useMyTeams],
    ["useMyProjects", useMyProjects],
  ])("exports %s as a function", (_name, hook) => {
    expect(typeof hook).toBe("function");
  });
});
