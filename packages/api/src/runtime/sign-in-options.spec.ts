import { describe, expect, it } from "vitest";

import { CreateFlowBodyPurpose } from "../generated/model/createFlowBodyPurpose";

import {
  ACCOUNT_NAME_MAX_LENGTH,
  FLOW_PURPOSES,
  isAccountName,
  isFlowPurpose,
  isTeamId,
  SIGN_IN_PARAMS,
  signInOptionsFromQuery,
  signInOptionsProblem,
  TEAM_ID_MAX_LENGTH,
} from "./sign-in-options.js";

describe("SIGN_IN_PARAMS", () => {
  it("names the parameters in snake_case, like next, flow and auth_request", () => {
    expect(SIGN_IN_PARAMS).toEqual({
      accountName: "account_name",
      flowPurpose: "flow_purpose",
      teamId: "team_id",
    });
  });
});

describe("FLOW_PURPOSES", () => {
  it("lists exactly the purposes the API accepts", () => {
    expect([...FLOW_PURPOSES].sort()).toEqual(Object.values(CreateFlowBodyPurpose).sort());
  });
});

describe("isFlowPurpose", () => {
  it.each(FLOW_PURPOSES.map((purpose) => [purpose]))("accepts %s", (purpose) => {
    expect(isFlowPurpose(purpose)).toBe(true);
  });

  it("refuses a purpose the server does not know", () => {
    expect(isFlowPurpose("enroll")).toBe(false);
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
        flowPurpose: "register",
        teamId: "t1",
      }),
    ).toBeUndefined();
  });

  it("skips an empty option", () => {
    expect(signInOptionsProblem({ accountName: "", flowPurpose: "" })).toBeUndefined();
  });

  it("names the purpose option without its value", () => {
    expect(signInOptionsProblem({ flowPurpose: "enroll" })).toEqual({
      option: "flowPurpose",
      message:
        "flowPurpose must be one of login, register, recovery, profiling, reauth, link_account.",
    });
  });

  it("names the account name option without its value", () => {
    expect(signInOptionsProblem({ accountName: "secret\n" })?.message).not.toContain("secret");
  });
});

describe("signInOptionsFromQuery", () => {
  it("reads the three parameters", () => {
    expect(
      signInOptionsFromQuery(
        new URLSearchParams("account_name=ada%40example.com&flow_purpose=register&team_id=t1"),
      ),
    ).toEqual({ accountName: "ada@example.com", flowPurpose: "register", teamId: "t1" });
  });

  it("leaves out a value that is not acceptable", () => {
    expect(
      signInOptionsFromQuery(new URLSearchParams("flow_purpose=enroll&account_name=a%0Ab")),
    ).toEqual({});
  });
});

describe("isTeamId", () => {
  it("accepts the longest id", () => {
    expect(isTeamId("t".repeat(TEAM_ID_MAX_LENGTH))).toBe(true);
  });

  it("refuses an id that is one character too long", () => {
    expect(isTeamId("t".repeat(TEAM_ID_MAX_LENGTH + 1))).toBe(false);
  });

  it.each([
    ["control", "team\n1"],
    ["bidirectional control", "team\u202E1"],
  ])("refuses a %s character", (_name, value) => {
    expect(isTeamId(value)).toBe(false);
  });

  it("is refused by signInOptionsProblem without echoing the value", () => {
    const problem = signInOptionsProblem({ teamId: "t".repeat(TEAM_ID_MAX_LENGTH + 1) });
    expect(problem?.option).toBe("teamId");
    expect(problem?.message).not.toContain("ttt");
  });

  it("is left out of the options read from a query", () => {
    const query = new URLSearchParams({ team_id: "t".repeat(TEAM_ID_MAX_LENGTH + 1) });
    expect(signInOptionsFromQuery(query)).toEqual({});
  });
});
