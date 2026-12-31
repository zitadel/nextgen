import { api } from "@/api/zitadel";
import { getConsoleProjectId } from "@/runtime/runtime";
import { nullOnForbidden } from "@/lib/api-error";
import type { IdpConnection, UserIdentityLink, Passkey } from "./model";

/**
 * Every connection in the project, newest first: the Connections list
 * as shown, and the slugs schemas and flows reference resolved from it. Or
 * `null` when the caller may not read them.
 *
 * `null` is the screen's only signal for `connection.read`: the console has no
 * effective-permissions read, so the refusal itself is the answer (the same
 * reading `fetchUsers` gives a refused expansion). It hides the Identity
 * providers tab and leaves the Sign-in tab on raw slugs. Any other failure is
 * a real error and reaches the route's error boundary.
 */
export function fetchAllIdps(projectId: string): Promise<IdpConnection[] | null> {
  return nullOnForbidden(
    api.queryConnections.all(projectId, {
      limit: 100,
      // The API sorts ascending by default.
      sorting: { field: "created_at", direction: "desc" },
    }),
  );
}

/** A user's linked provider accounts, oldest first: the order they were linked in. */
export function fetchUserIdentityLinks(
  projectId: string,
  userId: string,
): Promise<UserIdentityLink[]> {
  return api.listUserIdentityLinks.all(projectId, userId, { limit: 100 });
}

/**
 * The signed-in person's own linked provider accounts, oldest first, read with
 * the session alone (`GET /users/me/identity_links`): no grant needed, so it
 * answers for a platform user who holds none.
 */
export function fetchMyIdentityLinks(): Promise<UserIdentityLink[]> {
  return api.listMyIdentityLinks.all(getConsoleProjectId(), { limit: 100 });
}

/**
 * The signed-in person's own passkeys, newest first, read with the session
 * alone (`GET /users/me/passkeys`): no grant needed, so it answers for a
 * platform user who holds none.
 */
export function fetchMyPasskeys(): Promise<Passkey[]> {
  return api.listMyPasskeys.all(getConsoleProjectId(), { limit: 100 });
}

/**
 * When the signed-in person's password was set, `null` when they have none,
 * read with the session alone (`GET /users/me/password`).
 */
export async function fetchMyPasswordSetAt(): Promise<string | null> {
  return (await api.getMyPasswordState(getConsoleProjectId())).set_at ?? null;
}
