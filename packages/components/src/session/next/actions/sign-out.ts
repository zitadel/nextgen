import { getClient, type ZitadelProject } from "@zitadel/api/config";

import { emit } from "../../../internal/emit.js";
import { revokeSession } from "../../../orchestrator/api-client.js";
import type { SessionStore } from "../session.js";

/**
 * Signs out: ends the session, lets the page react, then goes to `redirectTo` if there is one. The
 * store reads the session again and tells the other tabs.
 *
 * @param store - The session store.
 * @param project - The project to sign out of.
 * @param options - Where to go afterwards.
 */
export async function signOut(
  store: SessionStore,
  project: ZitadelProject,
  options: { readonly redirectTo?: string } = {},
): Promise<void> {
  await store.mutate(
    async () => {
      await revokeSession(getClient(project), project);
      await emit(document, "zitadel-signout", {}, { waitForListeners: true });
    },
    {
      broadcast: "signed-out",
    },
  );
  if (options.redirectTo) {
    window.location.assign(options.redirectTo);
  }
}
