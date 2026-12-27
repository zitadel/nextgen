import { ZitadelRole } from "../../src/identifier/identifier.ts";
import { parseAccess, rule } from "../../src/mcp/rule.ts";

describe("RuleWritesTheVisibility", () => {
  it("writes the wire form", async () => {
    expect(rule({ roles: [ZitadelRole.from("admin")], team: { argument: "team_id" } })).toEqual({
      "com.zitadel/access": { roles: ["admin"], team: { argument: "team_id" } },
    });
  });
});

describe("ParseRule", () => {
  it.each([
    { public: true, scopes: ["a"] },
    { visibleToEveryone: "yes" },
    { public: true, visibleToEveryone: true },
    { public: "false" },
    { other: 1 },
    { scopes: [""] },
    { callers: [] },
    { callers: ["robot"] },
    { login: { maxAgeSeconds: 0 } },
    { team: { name: "x" } },
    "text",
  ])("refuses the malformed rule %j", async (value) => {
    expect(() => parseAccess(value)).toThrow("config_invalid (access)");
  });
});
