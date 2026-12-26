import { ZitadelPrincipal } from "../../src/dialect/dialect.ts";
import { ZitadelRole } from "../../src/identifier/identifiers.ts";
import { coaz, caller, parseAccess, rule } from "../../src/mcp/access.ts";

describe("rule", () => {
  it("writes the wire form", () => {
    expect(rule({ roles: [ZitadelRole.from("admin")], team: { argument: "team_id" } })).toEqual({
      "com.zitadel/access": { roles: ["admin"], team: { argument: "team_id" } },
    });
  });

  it.each([
    { public: true, scopes: ["a"] },
    { public: "false" },
    { other: 1 },
    { scopes: [""] },
    { callers: [] },
    { callers: ["robot"] },
    { login: { maxAgeSeconds: 0 } },
    { team: { name: "x" } },
    "text",
  ])("refuses the malformed rule %j", (value) => {
    expect(() => parseAccess(value)).toThrow("config_invalid (access)");
  });
});

describe("caller", () => {
  it("returns only a principal that the gate wrote", () => {
    const principal = new ZitadelPrincipal({ kind: "user", id: "u" as never });
    expect(caller({ http: { authInfo: { extra: { principal } } } })).toBe(principal);
    expect(caller({ http: { authInfo: { extra: { principal: { id: "u" } } } } })).toBeUndefined();
    expect(caller({})).toBeUndefined();
  });
});

describe("coaz", () => {
  it("declares a mapping with the caller as the subject", () => {
    const meta = coaz({ action: { name: "read" }, resource: { type: "doc", id: "1" } });
    expect(meta["net.openid.authzen/coaz-mcp"].evaluation.subject?.id).toBe("$token.sub");
  });

  it("refuses a mapping that has no resource", () => {
    expect(() => coaz({ action: { name: "read" } } as never)).toThrow("config_invalid");
  });
});
