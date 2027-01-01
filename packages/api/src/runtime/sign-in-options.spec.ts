import { describe, expect, it } from "vitest";

import {
  ACCOUNT_NAME_MAX_LENGTH,
  isAccountName,
  isSignInPurpose,
  SIGN_IN_PARAMS,
  SIGN_IN_PURPOSES,
  signInOptionsFromQuery,
  signInOptionsProblem,
} from "./sign-in-options.js";

describe("SIGN_IN_PARAMS", () => {
  it("names the parameters in snake_case, like next, sign_in and auth_request", () => {
    expect(SIGN_IN_PARAMS).toEqual({
      accountName: "account_name",
      purpose: "purpose",
    });
  });
});

describe("isSignInPurpose", () => {
  it.each(SIGN_IN_PURPOSES.map((purpose) => [purpose]))("accepts %s", (purpose) => {
    expect(isSignInPurpose(purpose)).toBe(true);
  });

  it("refuses a purpose there is no screen for", () => {
    expect(isSignInPurpose("enroll")).toBe(false);
  });
});

describe("isAccountName", () => {
  it("accepts the longest name", () => {
    expect(isAccountName("a".repeat(ACCOUNT_NAME_MAX_LENGTH))).toBe(true);
  });

  it("refuses a name that is one character too long", () => {
    expect(isAccountName("a".repeat(ACCOUNT_NAME_MAX_LENGTH + 1))).toBe(false);
  });

  it("counts a character outside the basic plane once", () => {
    expect(isAccountName("😀".repeat(ACCOUNT_NAME_MAX_LENGTH))).toBe(true);
  });

  it.each([
    ["a line feed", "ada\n"],
    ["a NUL", "ada\u0000"],
    ["a DEL", "ada\u007f"],
    ["a right-to-left override", "ada\u202E"],
    ["a left-to-right isolate", "ada\u2066"],
  ])("refuses %s", (_name, value) => {
    expect(isAccountName(value)).toBe(false);
  });
});

describe("signInOptionsProblem", () => {
  it("finds no problem in acceptable options", () => {
    expect(
      signInOptionsProblem({
        accountName: "ada@example.com",
        purpose: "register",
      }),
    ).toBeUndefined();
  });

  it("skips an empty option", () => {
    expect(signInOptionsProblem({ accountName: "", purpose: "" })).toBeUndefined();
  });

  it("names the purpose option without its value", () => {
    expect(signInOptionsProblem({ purpose: "enroll" })).toEqual({
      option: "purpose",
      message: "purpose must be one of login, register.",
    });
  });

  it("names the account name option without its value", () => {
    expect(signInOptionsProblem({ accountName: "secret\n" })?.message).not.toContain("secret");
  });
});

describe("signInOptionsFromQuery", () => {
  it("reads both parameters", () => {
    expect(
      signInOptionsFromQuery(
        new URLSearchParams("account_name=ada%40example.com&purpose=register"),
      ),
    ).toEqual({ accountName: "ada@example.com", purpose: "register" });
  });

  it("leaves out a value that is not acceptable", () => {
    expect(
      signInOptionsFromQuery(new URLSearchParams("purpose=enroll&account_name=a%0Ab")),
    ).toEqual({});
  });
});
