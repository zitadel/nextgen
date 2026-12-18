import { InvNotFoundError, InvPermissionDeniedError } from "@zitadel/api/generated/errors";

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
 * The page's first read, with a failure as a value: the Members tab stays
 * readable beside it. The effective permissions are not readable yet (console
 * ADR 0004 §5), so the refusal of this read is what says the viewer is no
 * admin: `inv.permission_denied` for a role that is too weak, and
 * `inv.not_found` where the caller's access does not reach the project's
 * invitations at all (a narrower grant). A list names no invitation, so its
 * `not_found` can mean nothing else.
 */
export async function readInvitationsForPage(projectId: string): Promise<InvitationsRead> {
  try {
    return await readInvitations(projectId);
  } catch (cause) {
    if (cause instanceof InvPermissionDeniedError || cause instanceof InvNotFoundError) {
      return { denied: true };
    }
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
  const page = await api.listInvitations(projectId, {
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
    role: ProjectRelation;
    /** Who the link is for, as a note to the administrators. */
    name?: string;
    /** The invitation this one replaces. */
    replaces?: string;
  },
): Promise<CreatedInvitation> {
  const { role, name, replaces } = invitation;
  const created = await api.createInvitation(projectId, {
    type: "project_member",
    project_member: { role },
    ...(name ? { metadata: { name } } : {}),
    ...(replaces ? { replaces_invitation_id: replaces } : {}),
  });
  trackEvent("invitation_created", {
    role: analyticsRole(created),
    invitation_journey_id: created.journey_id,
  });
  return { type: "project_member", role, link: created.link };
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
  const created = await api.createInvitation(projectId, {
    type: "user_activation",
    user_activation: { user_id: userId },
    ...(replaces ? { replaces_invitation_id: replaces } : {}),
  });
  trackEvent("invitation_created", {
    role: analyticsRole(created),
    invitation_journey_id: created.journey_id,
  });
  return { type: "user_activation", link: created.link };
}

/**
 * The newest pending `user_activation` invitation for a user, if any. One
 * filtered page (`user_id` + pending + user_activation); the API refuses a
 * second pending activation for the same user (#3736), so the first row is
 * the only match the Authentication tab needs.
 */
export async function readPendingUserActivation(
  projectId: string,
  userId: string,
): Promise<Invitation | undefined> {
  const page = await api.listInvitations(projectId, {
    limit: 1,
    status: ["pending"],
    type: "user_activation",
    user_id: userId,
  });
  return page.invitations[0];
}

/**
 * The Authentication tab's pending-activation read, with a failure as a value.
 * Listing invitations needs project admin: `inv.permission_denied` and
 * `inv.not_found` mean the viewer may not manage invitations, so the tab
 * hides the offer. Any other failure is shown, rather than read as "no
 * pending invite".
 */
export type PendingActivationRead =
  | { invitation: Invitation | undefined }
  | { denied: true }
  | { error: string };

export async function readPendingActivationForPage(
  projectId: string,
  userId: string,
): Promise<PendingActivationRead> {
  try {
    return { invitation: await readPendingUserActivation(projectId, userId) };
  } catch (cause) {
    if (cause instanceof InvPermissionDeniedError || cause instanceof InvNotFoundError) {
      return { denied: true };
    }
    return { error: describeError(cause, "The activation invitation could not be read.") };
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
