import { LocalPath } from "@zitadel/api/runtime/localpath";
import { describe, expect, it } from "vitest";

import { withLoginPageOptions, type ZitadelLoginPageOptions } from "../sign-in-options.js";

const LOGIN = LocalPath.parse("/login") as LocalPath;

describe("withLoginPageOptions()", () => {
  it("puts the account name, the purpose and the team on the query of the login page", () => {
    expect(
      withLoginPageOptions(
        LOGIN,
        { accountName: "ada@example.com", flowPurpose: "register", teamId: "team-1" },
        "signIn()",
      ).toString(),
    ).toBe("/login?account_name=ada%40example.com&flow_purpose=register&team_id=team-1");
  });

  it.each([
    ["an option that is omitted", {}],
    [
      "an option that is undefined",
      { accountName: undefined, flowPurpose: undefined, teamId: undefined },
    ],
    ["an option that is empty", { accountName: "", teamId: "" }],
  ] as [string, ZitadelLoginPageOptions][])("adds nothing for %s", (_name, options) => {
    expect(withLoginPageOptions(LOGIN, options, "signIn()").toString()).toBe("/login");
  });

  it("keeps the query that the login page already has", () => {
    expect(
      withLoginPageOptions(
        LocalPath.parse("/login?tab=sso") as LocalPath,
        { flowPurpose: "register" },
        "signIn()",
      ).toString(),
    ).toBe("/login?tab=sso&flow_purpose=register");
  });

  it.each([
    ["an unknown purpose", { flowPurpose: "enroll" }],
    ["an account name of 255 characters", { accountName: `secret-${"a".repeat(248)}` }],
    ["an account name with a control character", { accountName: "secret-ada\n" }],
  ] as const)("refuses %s without echoing it", (_name, options) => {
    expect(() =>
      withLoginPageOptions(LOGIN, { ...options } as never, "ensureAuthenticated()"),
    ).toThrow(
      expect.objectContaining({
        code: "E_ZITADEL_NAVIGATION_REFUSED",
        message: expect.stringMatching(/^ensureAuthenticated\(\) refused to navigate: /),
      }),
    );
    expect(() => withLoginPageOptions(LOGIN, { ...options } as never, "signIn()")).toThrow(
      expect.objectContaining({ message: expect.not.stringMatching(/secret-|enroll/) }),
    );
  });
});
