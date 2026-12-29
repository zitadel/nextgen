import type {
  CreateTeamMembership201,
  GetPlatformTeamRole200,
  GetTeam200,
  SetPlatformTeamRoleBodyRole,
} from "@zitadel/api/generated/model";

import { ApiService } from "@/lib/backend/api-service";
import type { ZitadelClient } from "@/lib/backend/client";
import { ConflictError, NotFoundError } from "@/lib/backend/errors";

/** A team, as a read returns it. */
export type TeamRecord = GetTeam200;

/** A team membership, as adding a member returns it. */
export type TeamMembership = CreateTeamMembership201;

/**
 * A member's role on one of the platform's teams, as a read or a change
 * returns it. Team roles are the platform's: a team of a customer project is
 * one of that project's tenants and holds none.
 */
export type TeamRole = GetPlatformTeamRole200;

/** The roles a member can hold on a team: `admin`, `editor` or `viewer`. */
export type TeamRoleName = SetPlatformTeamRoleBodyRole;

/** The roles a member can hold on a team, in the order help lists them. */
export const TEAM_ROLE_NAMES: readonly TeamRoleName[] = ["admin", "editor", "viewer"];

/**
 * What setting a member's role came to: `set` with the role they now hold, or
 * `last-admin` when the server refused to take `admin` from the last active
 * admin of a team.
 */
export type RoleSetOutcome = Readonly<
  | {
      outcome: "set";
      held: TeamRole;
    }
  | {
      outcome: "last-admin";
    }
>;

/**
 * What taking a member's role away came to: `removed`, or `last-admin` as for
 * {@link RoleSetOutcome}.
 */
export type RoleRemoveOutcome = Readonly<
  | {
      outcome: "removed";
    }
  | {
      outcome: "last-admin";
    }
>;

/**
 * What removing a member came to: `removed`, or `last-admin` when the user is
 * the team's last active admin and other members stay, which the server
 * refuses so every team, and every project a team holds, keeps an admin.
 */
export type RemoveMemberOutcome = Readonly<
  | {
      outcome: "removed";
    }
  | {
      outcome: "last-admin";
    }
>;

/**
 * The teams of one project: reading one by its name or id, and adding a user
 * to it or removing one.
 *
 * @remarks
 * A Service Layer (Fowler, PoEAA) over the generated API client, which plays
 * the Gateway: a command says what should happen and never which endpoint
 * serves it. Bound to one project at construction, so a call carries only what
 * is specific to it.
 */
export class TeamService extends ApiService {
  private readonly projectId: string;

  /**
   * Bind the service to a client and the project every call concerns.
   *
   * @param client - The client every call goes through.
   * @param projectId - The project every call concerns.
   */
  constructor(client: ZitadelClient, projectId: string) {
    super(client);
    this.projectId = projectId;
  }

  /**
   * Read the team a reference names: its id, or its name. `team_…` is read as
   * an id first, and a 404 reads as "that was a name", so a team whose name is
   * spelled like an id is still found. Anything else is a name, which the
   * server matches case-insensitively. Several teams can have it, so a name that
   * two of them have is refused. A deactivated team is found like any other,
   * because the server decides what it allows of one.
   *
   * @param reference - The team's id or name.
   * @returns The team.
   * @throws NotFoundError when the project holds no team of that id or name.
   * @throws ConflictError when more than one team has that name.
   */
  async get(reference: string): Promise<TeamRecord> {
    if (/^team_[a-zA-Z0-9_-]+$/.test(reference)) {
      try {
        return await this.client.getTeam(this.projectId, reference);
      } catch (error) {
        if (!(error instanceof NotFoundError) || error.status !== 404) {
          throw error;
        }
      }
    }
    const first = await this.client.queryTeams(this.projectId, {
      limit: 2,
      filter: [
        {
          field: "name",
          operation: "equals",
          value: reference,
        },
      ],
    });
    const [current, other] = first.teams;
    if (current !== undefined && other !== undefined) {
      throw new ConflictError(`More than one team is named "${reference}"`, {
        refused: "backend-team-ambiguous",
        details: {
          reference,
          teams: [current.id, other.id],
        },
      });
    }
    if (current === undefined) {
      throw new NotFoundError(`No team named "${reference}"`, {
        refused: "backend-team-unnamed",
      });
    }
    return current;
  }

  /**
   * Add a user to a team as an active member. Idempotent: adding a member
   * again changes nothing, and adding a removed one makes them active again.
   *
   * @param teamId - The team.
   * @param userId - The user to add.
   * @returns The membership.
   * @throws ConflictError when the user is not active, and any other failure
   * as the client raised it.
   */
  async addMember(teamId: string, userId: string): Promise<TeamMembership> {
    return this.client.createTeamMembership(this.projectId, teamId, {
      user_id: userId,
    });
  }

  /**
   * Remove a user from a team. Idempotent: removing a user who is not a member
   * changes nothing.
   *
   * @param teamId - The team.
   * @param userId - The user to remove.
   * @returns `removed`, or `last-admin` when the server refused to remove the
   * team's last active admin while other members stay.
   * @throws ConflictError for any other conflict, and any other failure as the
   * client raised it.
   */
  async removeMember(teamId: string, userId: string): Promise<RemoveMemberOutcome> {
    try {
      await this.client.deleteTeamMembership(this.projectId, teamId, userId);
      return { outcome: "removed" };
    } catch (error) {
      if (lastAdmin(error)) {
        return { outcome: "last-admin" };
      }
      throw error;
    }
  }

  /**
   * Read the role a member holds on one of the platform's teams. Membership
   * alone gives nothing (ADR 099 §2), so a member may hold none. Team roles
   * are the platform's own operations, whatever project the service is bound
   * to.
   *
   * @param teamId - The team.
   * @param userId - The member.
   * @returns The role, or `undefined` when they hold none.
   * @throws NotFoundError when the team is unknown, and any other failure as
   * the client raised it.
   */
  async getRole(teamId: string, userId: string): Promise<TeamRole | undefined> {
    try {
      return await this.client.getPlatformTeamRole(teamId, userId);
    } catch (error) {
      if (error instanceof NotFoundError && error.serverCode === "team.role_not_found") {
        return undefined;
      }
      throw error;
    }
  }

  /**
   * Give an active member a role on one of the platform's teams, in place of
   * the one they held. Idempotent: setting the role they hold changes nothing.
   *
   * @param teamId - The team.
   * @param userId - The member.
   * @param role - `admin`, `editor` or `viewer`.
   * @returns The role they now hold, or `last-admin` when taking `admin` from
   * the team's last active admin was refused.
   * @throws NotFoundError when the user is not an active member, and any other
   * failure as the client raised it.
   */
  async setRole(teamId: string, userId: string, role: TeamRoleName): Promise<RoleSetOutcome> {
    try {
      const held = await this.client.setPlatformTeamRole(teamId, userId, { role });
      return { outcome: "set", held };
    } catch (error) {
      if (lastAdmin(error)) {
        return { outcome: "last-admin" };
      }
      throw error;
    }
  }

  /**
   * Take a member's role on one of the platform's teams away; they stay a
   * member. Idempotent: a member who holds no role changes nothing.
   *
   * @param teamId - The team.
   * @param userId - The member.
   * @returns `removed`, or `last-admin` when taking `admin` from the team's
   * last active admin was refused.
   */
  async removeRole(teamId: string, userId: string): Promise<RoleRemoveOutcome> {
    try {
      await this.client.deletePlatformTeamRole(teamId, userId);
      return { outcome: "removed" };
    } catch (error) {
      if (lastAdmin(error)) {
        return { outcome: "last-admin" };
      }
      throw error;
    }
  }
}

/**
 * Whether a failure is the server refusing to leave a team without an active
 * admin: `team.last_admin`, or `proj.last_owner` for a team that holds a
 * project.
 *
 * @param error - The failure.
 * @returns Whether it is one of those two `409`s.
 */
function lastAdmin(error: unknown): boolean {
  return (
    error instanceof ConflictError &&
    (error.serverCode === "team.last_admin" || error.serverCode === "proj.last_owner")
  );
}
