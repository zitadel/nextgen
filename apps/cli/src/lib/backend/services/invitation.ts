import type {
  CreateInvitation201,
  GetInvitation200,
  ListInvitationsParams,
} from "@zitadel/api/generated/model";
import { pagedFunctions, type ZitadelClient } from "@/lib/backend/client";
import { ApiService, type Page, type PageOptions } from "@/lib/backend/api-service";
import { Paging } from "@zitadel/api/runtime/paging";

/** One invitation as the API reports it, without the link only a create returns. */
export type Invitation = Readonly<GetInvitation200>;

/** An invitation a create or replace just made, with the one-shot link to share. */
export type CreatedInvitation = Readonly<CreateInvitation201>;

/** The lifecycle states an invitation can be in. */
export type InvitationStatus = Invitation["status"];

/**
 * Every status but accepted: what the console and `invitation list` show by
 * default, and what a cancel deletes. Whoever accepted is a member now.
 */
export const UNACCEPTED_INVITATION_STATUSES: readonly InvitationStatus[] = [
  "pending",
  "expired",
  "rejected",
];

/** The kinds of invitation the API declares. */
export type InvitationType = Invitation["type"];

/** The project role a `project_member` invitation grants. */
export type InvitationRelation = Extract<
  Invitation,
  { type: "project_member" }
>["project_member"]["relation"];

/** What {@link InvitationService.create} makes for a project-member invite. */
export type ProjectMemberInvitationInput = Readonly<{
  type?: "project_member";
  relation: InvitationRelation;
  name?: string;
  replaces?: string;
}>;

/** What {@link InvitationService.create} makes for a user-activation invite. */
export type UserActivationInvitationInput = Readonly<{
  type: "user_activation";
  userId: string;
  replaces?: string;
}>;

/** What {@link InvitationService.create} makes. */
export type InvitationInput = ProjectMemberInvitationInput | UserActivationInvitationInput;

/** The filters, page size and cursor {@link InvitationService.page} takes. */
export type InvitationPageQuery = Omit<ListInvitationsParams, "project_id">;

/**
 * The role an invitation grants, in one word: the project relation, the team
 * role, or `activation` for a user-activation invite.
 *
 * @param invitation - The invitation.
 * @returns The role.
 */
export function invitationRole(invitation: Invitation): string {
  switch (invitation.type) {
    case "project_member":
      return invitation.project_member.relation;
    case "team_member":
      return invitation.team_member.role;
    case "user_activation":
      return "activation";
    default: {
      const _exhaustive: never = invitation;
      return _exhaustive;
    }
  }
}

/**
 * What the invitation grants, its type and role in one word: `project_viewer`,
 * `project_editor`, `project_admin`, `team_member`, or `user_activation`.
 *
 * @param invitation - The invitation.
 * @returns The type and role combined.
 */
export function invitationGrant(invitation: Invitation): string {
  switch (invitation.type) {
    case "project_member":
      return `project_${invitation.project_member.relation}`;
    case "team_member":
      return "team_member";
    case "user_activation":
      return "user_activation";
    default: {
      const _exhaustive: never = invitation;
      return _exhaustive;
    }
  }
}

/** The invitations of one project: create or replace, list, read and cancel (ADR 086). */
export class InvitationService extends ApiService {
  private readonly projectId: string;

  /**
   * Bind the service to a client and a project.
   *
   * @param client - The client every call goes through.
   * @param projectId - The project the invitations belong to.
   */
  constructor(client: ZitadelClient, projectId: string) {
    super(client);
    this.projectId = projectId;
  }

  /**
   * Invite someone into the project, or invite an existing user to activate, or
   * replace an invitation with a new one that keeps its journey.
   *
   * @param input - The type-specific fields and the invitation it replaces.
   * @returns The invitation and its link, which no later read returns.
   */
  async create(input: InvitationInput): Promise<CreatedInvitation> {
    if (input.type === "user_activation") {
      return this.client.createInvitation(
        {
          type: "user_activation",
          user_activation: { user_id: input.userId },
          ...(input.replaces === undefined ? {} : { replaces_invitation_id: input.replaces }),
        },
        { project_id: this.projectId },
      );
    }
    return this.client.createInvitation(
      {
        type: "project_member",
        project_member: {
          relation: input.relation,
        },
        ...(input.name === undefined ? {} : { metadata: { name: input.name } }),
        ...(input.replaces === undefined ? {} : { replaces_invitation_id: input.replaces }),
      },
      {
        project_id: this.projectId,
      },
    );
  }

  /**
   * List the project's invitations, newest first, a page at a time.
   *
   * @param query - The filters, the page size and the cursor to continue from.
   * @param options - `all` to drain every page instead of reading one.
   * @returns The items read, and the cursor to the next page when one remains.
   */
  async page(
    query: InvitationPageQuery = {},
    options: PageOptions = {},
  ): Promise<Page<Invitation>> {
    const paging = new Paging(pagedFunctions.listInvitations);
    const pages = this.client.listInvitations.pages({
      project_id: this.projectId,
      ...query,
    });
    return paging.collect(pages, {
      all: options.all === true,
    });
  }

  /**
   * Every invitation a cancel accepts, pending, expired or declined, for a
   * person to pick one from.
   *
   * @returns The cancellable invitations, newest first.
   */
  async cancellable(): Promise<readonly Invitation[]> {
    return this.client.listInvitations.all({
      project_id: this.projectId,
      status: [...UNACCEPTED_INVITATION_STATUSES],
    });
  }

  /**
   * Read one invitation.
   *
   * @param invitationId - The invitation to read.
   * @returns The invitation, without its link.
   */
  async get(invitationId: string): Promise<Invitation> {
    return this.client.getInvitation(invitationId, {
      project_id: this.projectId,
    });
  }

  /**
   * Cancel a pending invitation, so its link can no longer be redeemed.
   *
   * @param invitationId - The invitation to cancel.
   */
  async cancel(invitationId: string): Promise<void> {
    await this.client.cancelInvitation(invitationId, {
      project_id: this.projectId,
    });
  }
}
