import { apiErrorCode } from "@zitadel/api/runtime/fetch";

import { trackEvent } from "@/addon/analytics";
import { api } from "@/api/zitadel";
import { describeError } from "@/lib/api-error";
import { LIST_PAGE_SIZE } from "@/lib/paging";

import {
  analyticsRole,
  type CreatedInvitation,
  type Invitation,
  type InvitationPageState,
  isInvitationGone,
  isOpen,
  type ProjectRelation,
} from "./model";
import { clearInvitationToken, holdInvitationTokenFor } from "./token";

/**
 * The first page of a project's invitations, or why it could not be read.
 * `denied` is the server's answer that the viewer may not manage invitations,
 * which only the project's admins may: the page then offers no inviting.
 */
export type InvitationsRead =
  | { invitations: Invitation[]; nextPageToken?: string }
  | { denied: true }
  | { error: string };

/**
 * The server's refusals of the list for anyone who is not an admin of the
 * project: `inv.permission_denied` for a role that is too weak, and
 * `inv.not_found` where the caller's access does not reach the project's
 * invitations at all (a narrower grant). A list names no invitation, so its
 * `not_found` can mean nothing else.
 */
const LIST_DENIED = new Set(["inv.permission_denied", "inv.not_found"]);

/**
 * The page's first read, with a failure as a value: the Members tab stays
 * readable beside it. The effective permissions are not readable yet (console
 * ADR 0004 §5), so the refusal of this read is what says the viewer is no
 * admin.
 */
export async function readInvitationsForPage(projectId: string): Promise<InvitationsRead> {
  try {
    return await readInvitations(projectId);
  } catch (cause) {
    if (LIST_DENIED.has(apiErrorCode(cause) ?? "")) return { denied: true };
    return { error: describeError(cause, "The invitations could not be read.") };
  }
}

/**
 * The statuses the tab lists. An accepted invitation is left out: the person
 * it brought in is a row of the Members tab, and the server has erased the
 * name the link carried (root ADR 086, amendment of 2026-11-13).
 */
const LISTED: Invitation["status"][] = ["pending", "expired", "rejected"];

/**
 * `GET /invitations`: one page, newest first, of the project-member links still
 * worth a row, each with the person who made it. User-activation invitations
 * belong on the user detail page, not the Members invitations tab.
 */
export async function readInvitations(
  projectId: string,
  pageToken?: string,
): Promise<{ invitations: Invitation[]; nextPageToken?: string }> {
  const page = await api.listInvitations({
    project_id: projectId,
    limit: LIST_PAGE_SIZE,
    status: LISTED,
    type: "project_member",
    expand: ["inviter"],
    ...(pageToken ? { page_token: pageToken } : {}),
  });
  return { invitations: page.invitations, nextPageToken: page.next_page_token ?? undefined };
}

/**
 * `POST /invitations` for a project role, and the event that reports it. A
 * replacement (`replaces`) is a create too: the server deletes the invitation
 * it names and this response is the only time the new link exists.
 */
export async function createProjectInvitation(
  projectId: string,
  invitation: {
    relation: ProjectRelation;
    /** Who the link is for, as a note to the administrators. */
    name?: string;
    /** The invitation this one replaces. */
    replaces?: string;
  },
): Promise<CreatedInvitation> {
  const { relation, name, replaces } = invitation;
  const created = await api.createInvitation(
    {
      type: "project_member",
      project_member: { relation },
      ...(name ? { metadata: { name } } : {}),
      ...(replaces ? { replaces_invitation_id: replaces } : {}),
    },
    { project_id: projectId },
  );
  trackEvent("invitation_created", {
    role: analyticsRole(created),
    invitation_journey_id: created.journey_id,
  });
  return { type: "project_member", relation, link: created.link };
}

/**
 * `POST /invitations` for an existing user with no durable sign-in method yet
 * (root ADR 086 user_activation amendment). The project's
 * `invitation_login_url` must already be set; the link opens that URL with
 * `purpose=invite`. A replacement keeps the journey of the invitation it names.
 */
export async function createUserActivationInvitation(
  projectId: string,
  invitation: {
    userId: string;
    /** The invitation this one replaces. */
    replaces?: string;
  },
): Promise<CreatedInvitation> {
  const { userId, replaces } = invitation;
  const created = await api.createInvitation(
    {
      type: "user_activation",
      user_activation: { user_id: userId },
      ...(replaces ? { replaces_invitation_id: replaces } : {}),
    },
    { project_id: projectId },
  );
  trackEvent("invitation_created", {
    role: analyticsRole(created),
    invitation_journey_id: created.journey_id,
  });
  return { type: "user_activation", link: created.link };
}

/**
 * The newest pending `user_activation` invitation for a user, if any. Listing
 * has no user filter, so this walks every page of pending activation invites
 * until it finds the matching row (newest first from the API) or the list ends.
 *
 * Returns only the newest match: the user detail Authentication tab is built
 * around one pending link. The server should refuse a second pending activation
 * for the same user; until it does, older duplicates stay invisible here (and
 * off the Members tab, which filters `user_activation` out).
 */
export async function readPendingUserActivation(
  projectId: string,
  userId: string,
): Promise<Invitation | undefined> {
  let pageToken: string | undefined;
  for (;;) {
    const page = await api.listInvitations({
      project_id: projectId,
      limit: LIST_PAGE_SIZE,
      status: ["pending"],
      type: "user_activation",
      ...(pageToken ? { page_token: pageToken } : {}),
    });
    const match = page.invitations.find(
      (invitation) =>
        invitation.type === "user_activation" && invitation.user_activation.user_id === userId,
    );
    if (match) return match;
    const next = page.next_page_token ?? undefined;
    if (!next) return undefined;
    pageToken = next;
  }
}

/**
 * What the invitation page shows the signed-in person for the token the link
 * left in storage. It only looks the invitation up, which is a read, so
 * running it again can never spend the link. A token the server no longer
 * knows is cleared; a failure of any other kind keeps it for a retry. A token
 * someone else on this tab was already shown is not theirs (`token.ts`).
 */
export async function lookupStoredInvitation(viewerUserId: string): Promise<InvitationPageState> {
  const token = holdInvitationTokenFor(viewerUserId);
  if (!token) return { kind: "unavailable" };
  try {
    const invitation = await api.lookupInvitation({ token });
    if (isOpen(invitation)) return { kind: "open", token, invitation };
  } catch (cause) {
    if (!isInvitationGone(cause)) {
      return {
        kind: "error",
        message: describeError(cause, "The invitation could not be loaded. Try again."),
      };
    }
  }
  // Unknown to the server, or finished: the token is of no further use.
  clearInvitationToken();
  return { kind: "unavailable" };
}
