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

describe("RuleWritesTheProof", () => {
  it("writes and reads it", () => {
    const written = rule({ proof: "dpop" });
    expect(written).toEqual({ "com.zitadel/access": { proof: "dpop" } });
    expect(parseAccess(written["com.zitadel/access"])).toEqual({ proof: "dpop" });
  });

  it.each([["mtls"], [""], ["DPoP"], [true], [null]])("refuses the proof %j", (proof) => {
    expect(() => parseAccess({ proof })).toThrow("config_invalid (access)");
  });

  it("refuses a public rule with a proof", () => {
    expect(() => parseAccess({ public: true, proof: "dpop" })).toThrow("config_invalid (access)");
  });
});
