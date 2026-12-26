import { readFileSync } from "node:fs";
import { ZitadelRole, ZitadelTeamId } from "../../src/identifier/identifiers.ts";
import { checkExpectation, ZitadelV4Dialect, ZitadelV5Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelScope } from "../../src/identifier/identifiers.ts";

describe("ZitadelV4Dialect", () => {
  const dialect = new ZitadelV4Dialect();

  it("builds the scopes of a team, a provider and a project", () => {
    const scopes = dialect.scopes("t" as never, "i" as never, ["p" as never]).map(String);
    expect(scopes).toContain("urn:zitadel:iam:org:id:t");
    expect(scopes).toContain("urn:zitadel:iam:org:idp:id:i");
    expect(scopes).toContain("urn:zitadel:iam:org:project:id:p:aud");
  });

  it("reads roles with their organizations", () => {
    const principal = dialect.principal({
      sub: "u",
      auth_time: 10,
      scope: "a b",
      act: { sub: "boss" },
      "urn:zitadel:iam:user:resourceowner:id": "t1",
      "urn:zitadel:iam:org:project:roles": { admin: { t2: "x" } },
    });
    const admin = ZitadelRole.from("admin");
    expect(principal.kind).toBe("user");
    expect(principal.team).toBe("t1");
    expect(principal.actor).toBe("boss");
    expect(principal.hasRole(admin, "t2" as never)).toBe(true);
    expect(principal.hasRole(admin, "t1" as never)).toBe(false);
    expect(principal.hasScope(ZitadelScope.from("b"))).toBe(true);
    expect(principal.holds(admin)).toBe(false);
    expect(principal.withTeam("t2" as never).holds(admin)).toBe(true);
  });

  it("knows a service token and refuses a token without a subject", () => {
    expect(dialect.principal({ sub: "s", client_id: "s" }).kind).toBe("service");
    expect(() => dialect.principal({})).toThrow("token_invalid");
  });
});

describe("ZitadelV5Dialect", () => {
  const dialect = new ZitadelV5Dialect();

  it("uses team claims and scopes", () => {
    expect(dialect.scopes("t" as never, undefined).map(String)).toEqual(["team:t"]);
    const principal = dialect.principal({ sub: "u", sid: "s", team_id: "t", roles: ["r"] });
    expect(principal.hasRole(ZitadelRole.from("r"), "t" as never)).toBe(true);
  });
});

describe("checkExpectation", () => {
  it("needs an issuer and an audience", () => {
    expect(() => checkExpectation({ issuer: "i" as never, audiences: [] as never })).toThrow(
      "expectation",
    );
    expect(() =>
      checkExpectation({ issuer: "i" as never, audiences: ["a" as never] }),
    ).not.toThrow();
  });
});

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

interface RoleCase {
  name: string;
  dialect: string;
  claims: Record<string, unknown>;
  kind: string;
  team: string;
  roles: Record<string, string[]>;
}

describe("the shared role vectors", () => {
  it.each(vectors<{ cases: RoleCase[] }>("roles").cases)("$name", (one) => {
    const dialect = one.dialect === "v5" ? new ZitadelV5Dialect() : new ZitadelV4Dialect();
    const principal = dialect.principal(one.claims);
    expect({ kind: principal.kind, team: principal.team ?? "" }).toEqual({
      kind: one.kind,
      team: one.team,
    });
    const roles = principal.roles().map(String);
    expect([...roles].sort()).toEqual(Object.keys(one.roles).sort());
    for (const [role, teams] of Object.entries(one.roles)) {
      for (const team of teams) {
        expect(principal.hasRole(ZitadelRole.from(role), ZitadelTeamId.from(team))).toBe(true);
      }
    }
  });
});
