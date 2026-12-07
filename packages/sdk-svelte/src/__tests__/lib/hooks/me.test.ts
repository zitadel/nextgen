import { describe, expect, it } from "vitest";

import * as sdk from "../../../lib/index.js";

describe("self-scoped resource hooks", () => {
  it.each([
    "zitadelProfile",
    "zitadelUserSchema",
    "zitadelSessionDetails",
    "zitadelSessions",
    "zitadelPasskeys",
    "zitadelIdentityLinks",
    "zitadelConsents",
    "zitadelPasswordState",
    "zitadelAccessTokens",
    "zitadelTeams",
    "zitadelProjects",
  ])("exports %s as a function", (name) => {
    expect(typeof (sdk as Record<string, unknown>)[name]).toBe("function");
  });
});
