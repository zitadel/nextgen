import { ZitadelAccessToken } from "../../src/credential/credential.ts";
import { ZitadelRole, ZitadelTeamId } from "../../src/identifier/identifier.ts";
import { ZitadelJwt } from "../../src/jose/jose.ts";
import { fakeSigner } from "../../src/testkit/fakes.ts";
import { checkExpectation, ZitadelV4Dialect, ZitadelV5Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelScope } from "../../src/identifier/identifier.ts";

interface RoleCase {
  name: string;
  dialect: string;
  claims: Record<string, unknown>;
  kind: string;
  team: string;
  roles: Record<string, string[]>;
}

const v4 = new ZitadelV4Dialect();
const v5 = new ZitadelV5Dialect();

describe("V4Principal", () => {
  const dialect = v4;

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

  it("reads no role of another project and keeps the token out of the JSON", () => {
    const principal = v4.principal(
      { sub: "u", "urn:zitadel:iam:org:project:999:roles": { owner: { t1: "x" } } },
      ZitadelAccessToken.from("secret-token"),
    );
    expect(principal.hasRole(ZitadelRole.from("owner"))).toBe(false);
    expect(JSON.stringify(principal)).not.toContain("secret-token");
  });
});

describe("ServiceIsNeverTakenForAUser", () => {
  const dialect = v4;

  it("knows a service token and refuses a token without a subject", () => {
    expect(dialect.principal({ sub: "s", client_id: "s" }).kind).toBe("service");
    expect(() => dialect.principal({})).toThrow("token_invalid");
  });

  it.each([
    { sub: "job", client_id: "job", auth_time: 1 },
    { sub: "123", client_id: "job" },
  ])("takes %j for a service", (claims) => {
    expect(v4.principal(claims).kind).toBe("service");
  });
});

describe("Scopes", () => {
  const dialect = v4;

  it("builds the scopes of a team, a provider and a project", () => {
    const scopes = dialect.scopes("t" as never, "i" as never, ["p" as never]).map(String);
    expect(scopes).toContain("urn:zitadel:iam:org:id:t");
    expect(scopes).toContain("urn:zitadel:iam:org:idp:id:i");
    expect(scopes).toContain("urn:zitadel:iam:org:project:id:p:aud");
  });

  it("adds no scope on v5 without a team", () => {
    expect(v5.scopes(undefined, undefined)).toEqual([]);
  });
});

describe("V5Principal", () => {
  const dialect = v5;

  it("uses team claims and scopes", () => {
    expect(dialect.scopes("t" as never, undefined).map(String)).toEqual(["team:t"]);
    const principal = dialect.principal({ sub: "u", sid: "s", team_id: "t", roles: ["r"] });
    expect(principal.hasRole(ZitadelRole.from("r"), "t" as never)).toBe(true);
  });
});

describe("Expectation", () => {
  it("needs an issuer and an audience", () => {
    expect(() => checkExpectation({ issuer: "i" as never, audiences: [] as never })).toThrow(
      "expectation",
    );
    expect(() =>
      checkExpectation({ issuer: "i" as never, audiences: ["a" as never] }),
    ).not.toThrow();
  });

  it.each([
    [{ iss: "i", aud: "a" }, true],
    [{ iss: "i", aud: ["x", "a"] }, true],
    [{ iss: "i", aud: "a/" }, false],
    [{ iss: "i/", aud: "a" }, false],
    [{ iss: "i" }, false],
  ] as const)("matches %j: %s", async (claims, accepted) => {
    const signer = await fakeSigner();
    const jwt = new ZitadelJwt();
    const exp = Math.floor(Date.now() / 1000) + 60;
    const token = await jwt.sign({ ...claims, exp }, signer, {});
    const want = { issuer: "i", audiences: ["a"] };
    const taken = await jwt
      .verify(token, () => [signer.publicKey()], want)
      .then(
        () => true,
        () => false,
      );
    expect(taken).toBe(accepted);
  });
});

describe("ASignedV4TokenIsAUserOnlyWithTheApplicationInItsAudience", () => {
  // The claims of signed access tokens of ZITADEL v4.2.0: no claim of the login.
  // Only the audience tells a person from a machine.
  it.each([
    ["person", { sub: "1", client_id: "2", aud: ["9", "2", "7"] }, "user"],
    ["machine", { sub: "3", client_id: "job", aud: ["7"] }, "service"],
    ["no audience", { sub: "1", client_id: "2" }, "service"],
    ["own name is the sub", { sub: "job", client_id: "job", aud: ["job"] }, "service"],
    ["no client_id, no login", { sub: "1", aud: ["7"] }, "service"],
  ] as const)("reads %s", (_name, claims, kind) => {
    expect(v4.principal(claims).kind).toBe(kind);
  });
});

describe("AnIntrospectedMachineIsNotAUser", () => {
  it.each([
    ["a machine", { sub: "3", client_id: "job", username: "job" }, "service"],
    ["a person", { sub: "1", client_id: "2@shop", username: "ada" }, "user"],
    ["a session", { sub: "1", client_id: "ada", username: "ada", sid: "s" }, "user"],
    ["a subject with a session", { sub: "job", client_id: "job", sid: "s" }, "service"],
  ] as const)("reads %s", (_name, claims, kind) => {
    const login = { amr: ["pwd"], auth_time: 1_700_000_000 };
    expect(v4.principal({ ...claims, ...login }).kind).toBe(kind);
  });
});

const roles = (
  {
    cases: [
      {
        name: "v4 user",
        dialect: "v4",
        claims: {
          sub: "1",
          client_id: "2@shop",
          amr: ["pwd"],
          "urn:zitadel:iam:user:resourceowner:id": "acme",
          "urn:zitadel:iam:org:project:roles": {
            admin: {
              acme: "acme.example.com",
            },
            reader: {
              other: "other.example.com",
            },
          },
        },
        kind: "user",
        team: "acme",
        roles: {
          admin: ["acme"],
          reader: ["other"],
        },
      },
      {
        name: "v4 token without login claims",
        dialect: "v4",
        claims: {
          sub: "1",
          client_id: "2@shop",
        },
        kind: "service",
        team: "",
        roles: {},
      },
      {
        name: "v4 introspected machine",
        dialect: "v4",
        claims: {
          sub: "3",
          client_id: "job",
          username: "job",
          amr: ["pwd"],
          auth_time: 1700000000,
        },
        kind: "service",
        team: "",
        roles: {},
      },
      {
        name: "client credentials",
        dialect: "v4",
        claims: {
          sub: "job",
          client_id: "job",
          amr: ["pwd"],
        },
        kind: "service",
        team: "",
        roles: {},
      },
      {
        name: "v4 signed token of a person",
        dialect: "v4",
        claims: {
          sub: "1",
          client_id: "2",
          aud: ["9", "2", "7"],
        },
        kind: "user",
        team: "",
        roles: {},
      },
      {
        name: "v4 signed token of a machine",
        dialect: "v4",
        claims: {
          sub: "3",
          client_id: "job",
          aud: ["7"],
        },
        kind: "service",
        team: "",
        roles: {},
      },
      {
        name: "v4 personal access token",
        dialect: "v4",
        claims: {
          sub: "405716508086960131",
          aud: ["405716530299404291", "405716530249072643"],
        },
        kind: "service",
        team: "",
        roles: {},
      },
      {
        name: "v4 jwt-bearer machine",
        dialect: "v4",
        claims: {
          sub: "405716508086960131",
          client_id: "api-user",
          username: "api-user",
          aud: ["405716530249072643"],
          auth_time: 1798321896,
        },
        kind: "service",
        team: "",
        roles: {},
      },
      {
        name: "v5 user with roles",
        dialect: "v5",
        claims: {
          sub: "u1",
          client_id: "app",
          sid: "z1",
          team_id: "acme",
          roles: ["admin", "reader"],
        },
        kind: "user",
        team: "acme",
        roles: {
          admin: ["acme"],
          reader: ["acme"],
        },
      },
      {
        name: "v5 service",
        dialect: "v5",
        claims: {
          sub: "svc",
          client_id: "svc",
          team_id: "acme",
          roles: ["writer"],
        },
        kind: "service",
        team: "acme",
        roles: {
          writer: ["acme"],
        },
      },
      {
        name: "v5 service with its client in the audience",
        dialect: "v5",
        claims: {
          sub: "svc-id",
          client_id: "job",
          aud: ["job"],
        },
        kind: "service",
        team: "",
        roles: {},
      },
    ],
  } as { cases: RoleCase[] }
).cases;

describe("RoleVectors", () => {
  it.each(roles)("$name", (one) => {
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

  it.each(roles)("$name has no other role", (one) => {
    const principal = (one.dialect === "v5" ? v5 : v4).principal(one.claims);
    for (const team of Object.values(one.roles).flat()) {
      for (const role of principal.roles(ZitadelTeamId.from(team))) {
        expect(one.roles[String(role)]).toContain(team);
      }
    }
  });
});

describe("ANextgenPersonIsAUserWithItsAudienceOrADelegation", () => {
  it.each([
    ["the client in its audience", { sub: "1", client_id: "2", aud: ["2", "7"] }, "user"],
    [
      "a delegation of another client",
      { sub: "1", client_id: "job", aud: ["7"], delegation_id: "d" },
      "user",
    ],
    [
      "a delegation of a machine",
      { sub: "job", client_id: "job", aud: ["7"], delegation_id: "d" },
      "service",
    ],
    [
      "an empty delegation",
      { sub: "1", client_id: "job", aud: ["7"], delegation_id: "" },
      "service",
    ],
    ["no audience and no delegation", { sub: "1", client_id: "job", aud: ["7"] }, "service"],
  ] as const)("reads %s", (_name, claims, kind) => {
    expect(v5.principal(claims).kind).toBe(kind);
  });

  it("does not read a delegation as a person in ZITADEL v4", () => {
    expect(v4.principal({ sub: "1", client_id: "job", aud: ["7"], delegation_id: "d" }).kind).toBe(
      "service",
    );
  });
});
