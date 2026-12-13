import { describe, expect, it } from "vitest";

import { type RoleAssignment, type Member, initials, toMemberRows } from "./members";

const NOW = Date.parse("2026-11-19T12:00:00Z");
const OPS = { team_id: "team_ops", name: "Ops" };
const OWNERS = { team_id: "team_owner", name: "Founders" };

function roleAssignment(id: string, overrides: Partial<RoleAssignment> = {}): RoleAssignment {
  return {
    id,
    project_id: "proj_1",
    object_type: "project",
    role: "admin",
    created_at: "2026-09-01T10:00:00Z",
    ...overrides,
  } as RoleAssignment;
}

function person(userId: string, display?: string) {
  return { user_id: userId, display, identifier: `${userId}@acme.com` };
}

function member(userId: string, sources: Member["sources"]): Member {
  return { user: person(userId, userId), role: "admin", sources } as Member;
}

describe("toMemberRows", () => {
  it("gives a person one row for all their role assignments, roles strongest first", () => {
    const rows = toMemberRows(
      [],
      [
        roleAssignment("a", { role: "editor", user: person("maya") }),
        roleAssignment("b", { role: "admin", user: person("maya") }),
      ],
      undefined,
      NOW,
    );
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      kind: "user",
      roles: ["admin", "editor"],
      action: { kind: "remove-role", roleAssignmentIds: ["a"], role: "editor", keeps: "admin" },
    });
  });

  it("holds only the roles still live, and clears expired ones with the last", () => {
    const rows = toMemberRows(
      [],
      [
        roleAssignment("old", {
          role: "admin",
          user: person("maya"),
          expires_at: "2026-01-01T00:00:00Z",
        }),
        roleAssignment("now", { role: "viewer", user: person("maya") }),
        roleAssignment("gone", {
          role: "editor",
          user: person("sol"),
          expires_at: "2026-01-01T00:00:00Z",
        }),
      ],
      undefined,
      NOW,
    );
    expect(rows.find((row) => row.name === "maya@acme.com")).toMatchObject({
      roles: ["viewer"],
      action: { kind: "remove-access", roleAssignmentIds: ["old", "now"] },
    });
    expect(rows.find((row) => row.name === "sol@acme.com")).toMatchObject({
      roles: ["editor"],
      expiry: { kind: "expired" },
      action: { kind: "remove-access", roleAssignmentIds: ["gone"] },
    });
  });

  it("removes the weakest of three roles, keeping the strongest", () => {
    const rows = toMemberRows(
      [],
      (["viewer", "admin", "editor"] as const).map((relation) =>
        roleAssignment(relation, { role: relation, user: person("maya") }),
      ),
      undefined,
      NOW,
    );
    expect(rows[0]).toMatchObject({
      roles: ["admin", "editor", "viewer"],
      action: {
        kind: "remove-role",
        roleAssignmentIds: ["viewer"],
        role: "viewer",
        keeps: "admin",
      },
    });
  });

  it("clears every role assignment of a row whose roles have all expired", () => {
    const rows = toMemberRows(
      [],
      [
        roleAssignment("a", { user: person("maya"), expires_at: "2026-01-01T00:00:00Z" }),
        roleAssignment("b", {
          role: "viewer",
          user: person("maya"),
          expires_at: "2026-02-01T00:00:00Z",
        }),
      ],
      undefined,
      NOW,
    );
    expect(rows[0]).toMatchObject({
      roles: ["admin", "viewer"],
      expiry: { kind: "expired" },
      action: { kind: "remove-access", roleAssignmentIds: ["a", "b"] },
    });
  });

  it("says when the role a row keeps ends", () => {
    const rows = toMemberRows(
      [],
      [
        roleAssignment("a", { user: person("maya"), expires_at: "2026-11-23T00:00:00Z" }),
        roleAssignment("b", { role: "viewer", user: person("maya") }),
      ],
      undefined,
      NOW,
    );
    expect(rows[0]?.action).toEqual({
      kind: "remove-role",
      roleAssignmentIds: ["b"],
      role: "viewer",
      keeps: "admin",
      keepsUntil: "2026-11-23T00:00:00Z",
    });
  });

  it("offers the owning team's role assignment as a role to remove, never its access", () => {
    const rows = toMemberRows(
      [member("ada", [{ type: "owning_team", team: OWNERS }])],
      [roleAssignment("g", { role: "viewer", team: OWNERS, expires_at: "2026-01-01T00:00:00Z" })],
      undefined,
      NOW,
    );
    expect(rows[0]).toMatchObject({
      roles: [],
      expiry: { kind: "never" },
      action: { kind: "remove-role", roleAssignmentIds: ["g"], role: "viewer" },
    });
    expect(rows[0]?.action).not.toHaveProperty("keeps");
  });

  it("puts a person whose access expired after those who hold a role", () => {
    const rows = toMemberRows(
      [],
      [
        roleAssignment("a", { user: person("x", "Xed"), expires_at: "2026-01-01T00:00:00Z" }),
        roleAssignment("b", { role: "editor", user: person("y", "Yan") }),
      ],
      undefined,
      NOW,
    );
    expect(rows.map((row) => row.name)).toEqual(["Yan", "Xed"]);
  });

  it("names a person by display, then identifier, then id", () => {
    const rows = toMemberRows(
      [],
      [
        roleAssignment("a", {
          user: { user_id: "u1", display: "Maya", identifier: "maya@acme.com" },
        }),
        roleAssignment("b", { user: { user_id: "u2", identifier: "sol@acme.com" } }),
        roleAssignment("c", { user: { user_id: "u3" } }),
      ],
      undefined,
      NOW,
    );
    expect(rows.map((row) => [row.name, row.kind === "user" ? row.secondary : null])).toEqual([
      ["Maya", "maya@acme.com"],
      ["sol@acme.com", undefined],
      ["u3", undefined],
    ]);
  });

  it("ends a row's access with its last live role assignment", () => {
    const end = (expires: (string | undefined)[]) =>
      toMemberRows(
        [],
        expires.map((expires_at, index) =>
          roleAssignment(`g${index}`, {
            role: index === 0 ? "admin" : "editor",
            user: person("maya"),
            expires_at,
          }),
        ),
        undefined,
        NOW,
      )[0]?.expiry;
    expect(end([undefined])).toEqual({ kind: "never" });
    expect(end(["2026-12-31T00:00:00Z", "2027-01-31T00:00:00Z"])).toEqual({
      kind: "on",
      at: "2027-01-31T00:00:00Z",
    });
    expect(end(["2026-12-31T00:00:00Z", undefined])).toEqual({ kind: "never" });
    expect(end(["2026-01-01T00:00:00Z", "2027-01-31T00:00:00Z"])).toEqual({
      kind: "on",
      at: "2027-01-31T00:00:00Z",
    });
    expect(end(["2026-01-01T00:00:00Z"])).toEqual({ kind: "expired" });
  });

  it("lists a team with the people the members list names it for", () => {
    const rows = toMemberRows(
      [
        member("zoe", [{ type: "role_assignment", role_assignment_id: "t", team: OPS }]),
        member("ada", [{ type: "role_assignment", role_assignment_id: "t", team: OPS }]),
      ],
      [roleAssignment("t", { role: "viewer", team: OPS })],
      undefined,
      NOW,
    );
    expect(rows).toHaveLength(1);
    expect(rows[0]).toMatchObject({
      kind: "team",
      name: "Ops",
      roles: ["viewer"],
      action: { kind: "remove-access", roleAssignmentIds: ["t"] },
    });
    expect(rows[0]?.kind === "team" && rows[0].members.map((each) => each.userId)).toEqual([
      "ada",
      "zoe",
    ]);
  });

  it("names a team by its id until a ref carries its name", () => {
    const rows = toMemberRows(
      [
        member("maya", [
          { type: "role_assignment", role_assignment_id: "t", team: { team_id: "team_ops" } },
        ]),
      ],
      [roleAssignment("a", { user: person("maya") }), roleAssignment("t", { team: OPS })],
      undefined,
      NOW,
    );
    expect(rows.map((row) => row.name)).toEqual(["maya@acme.com", "Ops"]);
    expect(rows[0]).toMatchObject({ teams: ["Ops"] });
    expect(
      toMemberRows([], [roleAssignment("t", { team: { team_id: "team_x" } })], undefined, NOW)[0]
        ?.name,
    ).toBe("team_x");
  });

  it("keeps a team whose role assignment reaches nobody", () => {
    const rows = toMemberRows([], [roleAssignment("t", { team: OPS })], undefined, NOW);
    expect(rows[0]).toMatchObject({ kind: "team", members: [] });
  });

  it("lists the owning team with no role of its own and nothing to revoke", () => {
    const rows = toMemberRows(
      [member("ada", [{ type: "owning_team", team: OWNERS }])],
      [],
      undefined,
      NOW,
    );
    expect(rows[0]).toMatchObject({
      kind: "team",
      name: "Founders",
      roles: [],
      expiry: { kind: "never" },
      action: undefined,
    });
  });

  it("marks the viewer, puts them first and offers them nothing", () => {
    const rows = toMemberRows(
      [],
      [
        roleAssignment("a", { user: person("ada", "Ada") }),
        roleAssignment("b", { role: "viewer", user: person("me", "Zed") }),
      ],
      "me",
      NOW,
    );
    expect(rows.map((row) => row.name)).toEqual(["Zed", "Ada"]);
    expect(rows[0]).toMatchObject({ self: true, action: undefined });
  });

  it("orders people by role, then name, before teams by name", () => {
    const rows = toMemberRows(
      [],
      [
        roleAssignment("1", { role: "viewer", user: person("a", "Amy") }),
        roleAssignment("2", { role: "admin", user: person("b", "Bea") }),
        roleAssignment("3", { role: "admin", user: person("c", "Al") }),
        roleAssignment("4", { team: { team_id: "t2", name: "Zeta" } }),
        roleAssignment("5", { team: { team_id: "t1", name: "Alpha" } }),
      ],
      undefined,
      NOW,
    );
    expect(rows.map((row) => row.name)).toEqual(["Al", "Bea", "Amy", "Alpha", "Zeta"]);
  });

  it("names the teams a person also holds the project through", () => {
    const rows = toMemberRows(
      [member("maya", [{ type: "role_assignment", role_assignment_id: "t", team: OPS }])],
      [roleAssignment("a", { user: person("maya") }), roleAssignment("t", { team: OPS })],
      undefined,
      NOW,
    );
    expect(rows.find((row) => row.kind === "user")).toMatchObject({ teams: ["Ops"] });
  });
});

describe("initials", () => {
  it("takes the first letters of two words, or two of one", () => {
    expect(initials("Theo Müller")).toBe("TM");
    expect(initials("ada@acme.com")).toBe("AD");
  });
});
