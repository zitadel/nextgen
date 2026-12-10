import { api } from "@/api/zitadel";
import { describeError } from "@/lib/api-error";

import { type InvitationPageState, isInvitationGone, isOpen } from "./model";
import { clearInvitationToken, holdInvitationTokenFor } from "./token";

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
