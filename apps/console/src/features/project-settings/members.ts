import type { api } from "@/api/zitadel";

export type Member = Awaited<ReturnType<typeof api.listProjectMembers>>["members"][number];
export type RoleAssignment = Awaited<
  ReturnType<typeof api.queryRoleAssignments>
>["role_assignments"][number];
type Relation = RoleAssignment["role"];

/** A stronger role includes the weaker ones (`GET /projects/{id}/members`). */
const STRENGTH: Record<Relation, number> = { viewer: 0, editor: 1, admin: 2 };

/** When a row's access ends: never, on a date, or already. */
export type Expiry = { kind: "never" } | { kind: "on"; at: string } | { kind: "expired" };

/** What a row's menu offers, from the role assignments it can revoke. */
export type RowAction =
  | { kind: "remove-access"; roleAssignmentIds: string[] }
  | {
      kind: "remove-role";
      roleAssignmentIds: string[];
      role: Relation;
      /**
       * The role the row keeps. Absent for the team that owns the project,
       * which keeps the project: its members keep the roles they hold on it.
       */
      keeps?: Relation;
      /** When the kept role ends, where it does. */
      keepsUntil?: string;
    };

/** A person as the table names them. */
export interface Person {
  userId: string;
  name: string;
  /** The identifier, under a display name; absent when the name is the identifier. */
  secondary?: string;
}

interface PersonRow extends Person {
  kind: "user";
  key: string;
  self: boolean;
  /** Their own role assignments' roles, strongest first. */
  roles: Relation[];
  expiry: Expiry;
  /** The teams they also hold the project through. */
  teams: string[];
  action?: RowAction;
}

interface TeamRow {
  kind: "team";
  key: string;
  name: string;
  roles: Relation[];
  expiry: Expiry;
  /** The people listed through the team. */
  members: Person[];
  /** The team that owns the project, which holds it until it leaves. */
  owning: boolean;
  action?: RowAction;
}

export type MemberRow = PersonRow | TeamRow;

/**
 * The table's rows: one per person with role assignments of their own, then one per
 * team, each team holding the people the members list names it for.
 *
 * The role assignments say what a row holds and when it ends, since the members list
 * leaves out expired role assignments and role assignments weaker than a person's strongest role.
 * The members list says who holds the project through a team and which team
 * owns it, which no role assignment records. It names a person for a team only where the
 * team gives them their strongest role, so a team's people can be more than
 * it lists.
 *
 * People run the viewer first, then the strongest role they hold now, then
 * name, with expired rows last; teams by name.
 */
export function toMemberRows(
  members: Member[],
  roleAssignments: RoleAssignment[],
  viewerUserId: string | undefined,
  now: number = Date.now(),
): MemberRow[] {
  const people = new Map<string, { person: Person; roleAssignments: RoleAssignment[] }>();
  const teams = new Map<
    string,
    { name: string; roleAssignments: RoleAssignment[]; owning: boolean; members: Person[] }
  >();
  const teamOf = (teamId: string, name?: string) => {
    let team = teams.get(teamId);
    if (!team) {
      team = { name: name ?? teamId, roleAssignments: [], owning: false, members: [] };
      teams.set(teamId, team);
    } else if (name && team.name === teamId) {
      team.name = name;
    }
    return team;
  };

  for (const roleAssignment of roleAssignments) {
    if (roleAssignment.team) {
      teamOf(roleAssignment.team.team_id, roleAssignment.team.name).roleAssignments.push(
        roleAssignment,
      );
    } else if (roleAssignment.user) {
      const entry = people.get(roleAssignment.user.user_id) ?? {
        person: toPerson(roleAssignment.user),
        roleAssignments: [],
      };
      entry.roleAssignments.push(roleAssignment);
      people.set(roleAssignment.user.user_id, entry);
    }
  }

  const teamsByUser = new Map<string, string[]>();
  for (const member of members) {
    const person = toPerson(member.user);
    for (const source of member.sources) {
      if (!source.team) continue;
      const team = teamOf(source.team.team_id, source.team.name);
      if (source.type === "owning_team") team.owning = true;
      if (!team.members.some((known) => known.userId === person.userId)) {
        team.members.push(person);
        teamsByUser.set(person.userId, [
          ...(teamsByUser.get(person.userId) ?? []),
          source.team.team_id,
        ]);
      }
    }
  }

  const personRows: PersonRow[] = [...people.values()].map(({ person, roleAssignments: own }) => {
    const { roles, action } = holding(own, now);
    const self = person.userId === viewerUserId;
    return {
      ...person,
      kind: "user",
      key: `user:${person.userId}`,
      self,
      roles,
      expiry: expiryOf(own, now),
      teams: (teamsByUser.get(person.userId) ?? []).map(
        (teamId) => teams.get(teamId)?.name ?? teamId,
      ),
      // Leaving a project is the viewer's own action, which has no endpoint
      // yet (#2863), so their row offers nothing.
      action: self ? undefined : action,
    };
  });

  const teamRows: TeamRow[] = [...teams.entries()].map(([teamId, team]) => {
    const { roles, action } = holding(team.roleAssignments, now, team.owning);
    return {
      kind: "team",
      key: `team:${teamId}`,
      name: team.name,
      roles,
      // Owning the project ends only when the team leaves it, never by date.
      expiry: team.owning ? { kind: "never" } : expiryOf(team.roleAssignments, now),
      members: [...team.members].sort((a, b) => byName(a.name, b.name)),
      owning: team.owning,
      action,
    };
  });

  personRows.sort(
    (a, b) => Number(b.self) - Number(a.self) || rank(b) - rank(a) || byName(a.name, b.name),
  );
  teamRows.sort((a, b) => byName(a.name, b.name));
  return [...personRows, ...teamRows];
}

/**
 * A user ref names a person by `display`, falling back to `identifier`, then
 * `user_id` (ADR 058 §3); the identifier goes beneath a display name.
 */
function toPerson(user: { user_id: string; display?: string; identifier?: string }): Person {
  return {
    userId: user.user_id,
    name: user.display ?? user.identifier ?? user.user_id,
    secondary: user.display ? user.identifier : undefined,
  };
}

/**
 * What a row holds and what its menu offers. The roles are its live role assignments';
 * with none live, the ones that expired, which removing access clears.
 *
 * One role: removing access revokes every role assignment, expired ones included. More
 * than one: removing a role revokes the weakest, and the row keeps the
 * strongest for as long as that one lasts.
 *
 * The team that owns the project holds it without a role assignment: each of
 * its members holds the role they hold on the team (ADR 099), which no row
 * here shows. Any role assignment the team also has is a role to remove,
 * never its access.
 */
function holding(
  roleAssignments: RoleAssignment[],
  now: number,
  owning = false,
): { roles: Relation[]; action?: RowAction } {
  const live = roleAssignments.filter((roleAssignment) => isLive(roleAssignment, now));
  if (owning) {
    const granted = sortRoles(
      (live.length > 0 ? live : roleAssignments).map((roleAssignment) => roleAssignment.role),
    );
    const weakest = granted.at(-1);
    return {
      roles: sortRoles(live.map((roleAssignment) => roleAssignment.role)),
      action: weakest && {
        kind: "remove-role",
        roleAssignmentIds: roleAssignments
          .filter((roleAssignment) => roleAssignment.role === weakest)
          .map((roleAssignment) => roleAssignment.id),
        role: weakest,
      },
    };
  }
  if (roleAssignments.length === 0) return { roles: [] };
  const removeAccess: RowAction = {
    kind: "remove-access",
    roleAssignmentIds: roleAssignments.map((roleAssignment) => roleAssignment.id),
  };
  if (live.length === 0) {
    return {
      roles: sortRoles(roleAssignments.map((roleAssignment) => roleAssignment.role)),
      action: removeAccess,
    };
  }
  const roles = sortRoles(live.map((roleAssignment) => roleAssignment.role));
  const [strongest] = roles;
  const weakest = roles.at(-1);
  if (roles.length === 1 || !strongest || !weakest) return { roles, action: removeAccess };
  const kept = expiryOf(
    live.filter((roleAssignment) => roleAssignment.role === strongest),
    now,
  );
  return {
    roles,
    action: {
      kind: "remove-role",
      roleAssignmentIds: live
        .filter((roleAssignment) => roleAssignment.role === weakest)
        .map((roleAssignment) => roleAssignment.id),
      role: weakest,
      keeps: strongest,
      keepsUntil: kept.kind === "on" ? kept.at : undefined,
    },
  };
}

/** People sort by the strongest role they hold now; a row that expired holds none. */
function rank(row: PersonRow): number {
  return row.expiry.kind === "expired" ? -1 : STRENGTH[row.roles[0] ?? "viewer"];
}

function isLive(roleAssignment: RoleAssignment, now: number): boolean {
  return !roleAssignment.expires_at || Date.parse(roleAssignment.expires_at) > now;
}

/** Each role once, strongest first. */
function sortRoles(relations: Relation[]): Relation[] {
  return [...new Set(relations)].sort((a, b) => STRENGTH[b] - STRENGTH[a]);
}

/**
 * The row's access ends when its last live role assignment does: never if one has no
 * end, else on the latest end. With no live role assignment left it has expired.
 */
function expiryOf(roleAssignments: RoleAssignment[], now: number): Expiry {
  const live = roleAssignments.filter((roleAssignment) => isLive(roleAssignment, now));
  if (live.length === 0)
    return roleAssignments.length === 0 ? { kind: "never" } : { kind: "expired" };
  const ends = live.map((roleAssignment) => roleAssignment.expires_at);
  if (ends.some((end) => !end)) return { kind: "never" };
  const latest = ends.reduce((a, b) => (Date.parse(b as string) > Date.parse(a as string) ? b : a));
  return { kind: "on", at: latest as string };
}

function byName(a: string, b: string): number {
  return a.localeCompare(b, undefined, { sensitivity: "base" });
}

/** `Theo Müller` → `TM`; one word gives its first two letters. */
export function initials(name: string): string {
  const words = name.trim().split(/\s+/).filter(Boolean);
  const letters =
    words.length > 1
      ? `${words[0]?.[0] ?? ""}${words[1]?.[0] ?? ""}`
      : (words[0] ?? "").slice(0, 2);
  return letters.toUpperCase();
}
