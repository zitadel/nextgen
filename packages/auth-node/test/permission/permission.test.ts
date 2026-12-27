import { ZitadelPrincipal } from "../../src/dialect/dialect.ts";
import { ZitadelRole, ZitadelScope } from "../../src/identifier/identifier.ts";
import {
  ZitadelAction,
  ZitadelObjectRef,
  ZitadelPermissions,
  ZitadelRoleDecider,
  ZitadelScopeDecider,
} from "../../src/permission/permission.ts";

const principal = new ZitadelPrincipal({
  kind: "user",
  id: "u" as never,
  team: "t" as never,
  roles: new Map([["admin", ["t" as never]]]),
  scopes: [ZitadelScope.from("root")],
});

describe("Decide", () => {
  const permissions = new ZitadelPermissions();
  const ask = async (subject: ZitadelRole | ZitadelScope, team?: string) =>
    (await permissions.decide([{ principal, subject, team: team as never }]))[0]?.allowed;

  it("keeps roles and scopes apart", async () => {
    await expect(ask(ZitadelRole.from("admin"))).resolves.toBe(true);
    await expect(ask(ZitadelScope.from("admin"))).resolves.toBe(false);
    await expect(ask(ZitadelRole.from("root"))).resolves.toBe(false);
  });

  it("looks at the named team", async () => {
    await expect(ask(ZitadelRole.from("admin"), "other")).resolves.toBe(false);
  });

  it("gives an action to the own decider", async () => {
    const own = new ZitadelPermissions([{ decide: async () => [{ allowed: true }] }]);
    const object = new ZitadelObjectRef("document", "42");
    await expect(
      own.decide([{ principal, subject: ZitadelAction.from("edit"), object }]),
    ).resolves.toEqual([{ allowed: true }]);
  });

  it("gives config_invalid for a question that nothing can answer", async () => {
    const action = ZitadelAction.from("read");
    await expect(permissions.decide([{ principal, subject: action }])).rejects.toMatchObject({
      code: "config_invalid",
    });
    const object = new ZitadelObjectRef("document", "1");
    await expect(
      permissions.decide([{ principal, subject: ZitadelRole.from("a"), object }]),
    ).rejects.toMatchObject({
      code: "config_invalid",
    });
  });

  it("denies when a decider answers nothing", async () => {
    const own = new ZitadelPermissions([{ decide: async () => [] }]);
    await expect(
      own.decide([{ principal, subject: ZitadelAction.from("read") }]),
    ).rejects.toMatchObject({ code: "server_refused" });
  });

  it("refuses a role question to the scope decider", async () => {
    await expect(
      new ZitadelScopeDecider().decide([{ principal, subject: ZitadelRole.from("admin") }]),
    ).rejects.toMatchObject({ code: "config_invalid" });
  });

  it("refuses empty names", () => {
    expect(() => ZitadelAction.from("")).toThrow("config_invalid (action)");
    expect(() => new ZitadelObjectRef("", "1")).toThrow("config_invalid (object)");
  });
});

describe("ARoleNeedsATeam", () => {
  it("never counts a role of some team when the caller has no team", async () => {
    const homeless = new ZitadelPrincipal({
      kind: "user",
      id: "u" as never,
      roles: new Map([["admin", ["t" as never]]]),
    });
    const [answer] = await new ZitadelPermissions().decide([
      { principal: homeless, subject: ZitadelRole.from("admin") },
    ]);
    expect(answer?.allowed).toBe(false);
  });

  it("refuses a role that belongs to no team", async () => {
    const nextgen = new ZitadelPrincipal({
      kind: "user",
      id: "u" as never,
      scopes: [],
      roles: new Map([["admin", []]]),
      claims: {},
    } as never);
    const [answer] = await new ZitadelRoleDecider().decide([
      { principal: nextgen, subject: ZitadelRole.from("admin") },
    ]);
    expect(answer?.allowed).toBe(false);
  });
});
