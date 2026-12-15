import { ProjLastOwnerError } from "@zitadel/api/generated/errors";
import type { CreateTeamMembership201, GetTeam200 } from "@zitadel/api/generated/model";

import { ApiService } from "@/lib/backend/api-service";
import type { ZitadelClient } from "@/lib/backend/client";
import { ConflictError, NotFoundError } from "@/lib/backend/errors";

/** A team, as a read returns it. */
export type TeamRecord = GetTeam200;

/** A team membership, as adding a member returns it. */
export type TeamMembership = CreateTeamMembership201;

/**
 * What removing a member came to: `removed`, or `last-owner` when the user is
 * the last active member of a team that owns a project, which the server
 * refuses so the project keeps an owner.
 */
export type RemoveMemberOutcome = Readonly<
  | {
      outcome: "removed";
    }
  | {
      outcome: "last-owner";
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
   * server matches case-insensitively and holds once per project, so the first
   * row is the team. A deactivated team is found like any other, because the
   * server decides what it allows of one.
   *
   * @param reference - The team's id or name.
   * @returns The team.
   * @throws NotFoundError when the project holds no team of that id or name.
   */
  async get(reference: string): Promise<TeamRecord> {
    if (/^team_[a-zA-Z0-9_-]+$/.test(reference)) {
      try {
        return await this.client.getTeam(reference);
      } catch (error) {
        if (!(error instanceof NotFoundError) || error.status !== 404) {
          throw error;
        }
      }
    }
    const first = await this.client.queryTeams(
      {
        limit: 1,
        filter: [
          {
            field: "name",
            operation: "equals",
            value: reference,
          },
        ],
      },
      { project_id: this.projectId },
    );
    const current = first.teams[0];
    if (current === undefined) {
      throw new NotFoundError(`No team named "${reference}"`, {
        hint: "Run `team list` to see the teams this project has.",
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
    return this.client.createTeamMembership(teamId, {
      user_id: userId,
    });
  }

  /**
   * Remove a user from a team. Idempotent: removing a user who is not a member
   * changes nothing.
   *
   * @param teamId - The team.
   * @param userId - The user to remove.
   * @returns `removed`, or `last-owner` when the server refused to remove the
   * last active member of a team that owns a project.
   * @throws ConflictError for any other conflict, and any other failure as the
   * client raised it.
   */
  async removeMember(teamId: string, userId: string): Promise<RemoveMemberOutcome> {
    try {
      await this.client.deleteTeamMembership(teamId, userId);
      return { outcome: "removed" };
    } catch (error) {
      if (error instanceof ConflictError && error.cause instanceof ProjLastOwnerError) {
        return { outcome: "last-owner" };
      }
      throw error;
    }
  }
}
