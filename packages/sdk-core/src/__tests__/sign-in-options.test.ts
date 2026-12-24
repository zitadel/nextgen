import { LocalPath } from "@zitadel/api/runtime/localpath";
import { describe, expect, it } from "vitest";

import { fail } from "../fail.js";
import { withLoginPageOptions, type ZitadelLoginPageOptions } from "../sign-in-options.js";

const LOGIN = LocalPath.parse("/login") ?? fail(new Error("/login must be a local path"));

const LOGIN_WITH_QUERY =
  LocalPath.parse("/login?tab=sso") ?? fail(new Error("/login?tab=sso must be a local path"));

/**
 * Sign-in options that add nothing to the login page, as `[name, options]`.
 */
const EMPTY_OPTIONS: [string, ZitadelLoginPageOptions][] = [
  ["an option that is omitted", {}],
  [
    "an option that is undefined",
    { accountName: undefined, flowPurpose: undefined, teamId: undefined },
  ],
  ["an option that is empty", { accountName: "", teamId: "" }],
];

/**
 * Sign-in options that are refused, as `[name, options]`. A value that starts with `secret-` must
 * not reach the error message.
 */
const REFUSED_OPTIONS: [string, ZitadelLoginPageOptions][] = [
  ["an account name of 255 characters", { accountName: `secret-${"a".repeat(248)}` }],
  ["an account name with a control character", { accountName: "secret-ada\n" }],
  ["a team id of 129 characters", { teamId: `secret-${"t".repeat(122)}` }],
];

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

  it.each(EMPTY_OPTIONS)("adds nothing for %s", (_name, options) => {
    expect(withLoginPageOptions(LOGIN, options, "signIn()").toString()).toBe("/login");
  });

  it("keeps the query that the login page already has", () => {
    expect(
      withLoginPageOptions(LOGIN_WITH_QUERY, { flowPurpose: "register" }, "signIn()").toString(),
    ).toBe("/login?tab=sso&flow_purpose=register");
  });

  it.each(REFUSED_OPTIONS)("refuses %s without echoing it", (_name, options) => {
    expect(() => withLoginPageOptions(LOGIN, options, "ensureAuthenticated()")).toThrow(
      expect.objectContaining({
        code: "E_ZITADEL_NAVIGATION_REFUSED",
        message: expect.stringMatching(/^ensureAuthenticated\(\) refused to navigate: /),
      }),
    );
    expect(() => withLoginPageOptions(LOGIN, options, "signIn()")).toThrow(
      expect.objectContaining({ message: expect.not.stringMatching(/secret-/) }),
    );
  });
});
