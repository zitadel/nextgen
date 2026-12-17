import { getClient, type ZitadelProject } from "@zitadel/api/config";

import { getSession, type SessionIdentity } from "../../orchestrator/api-client.js";
import { BroadcastingStore } from "./store/broadcasting-store.js";
import { QueryStore } from "./store/query-store.js";

/**
 * What other tabs can be told about the session.
 */
export type SessionMessage = "signed-in" | "signed-out";

/**
 * The session store: a query store for the data, wrapped so that it talks to other tabs.
 */
export type SessionStore = BroadcastingStore<SessionIdentity | null, SessionMessage>;

/**
 * Builds the session store of a project. This is the only place that knows how it is put together.
 *
 * @param project - The project whose session to hold.
 * @returns The store.
 */
export function createSessionStore(project: ZitadelProject): SessionStore {
  return new BroadcastingStore(
    new QueryStore(async () => {
      try {
        return await getSession(getClient(project), project);
      } catch (error) {
        if ((error as { status?: number }).status === 401) {
          return null;
        }
        throw error;
      }
    }),
    `zitadel-session:${project.projectId}`,
  );
}
