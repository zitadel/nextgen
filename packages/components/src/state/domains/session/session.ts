import { getClient, type ZitadelProject } from "@zitadel/api/config";
import { AuthUnauthorizedError, SessNotFoundError } from "@zitadel/api/generated/errors";

import { emit } from "../../../internal/emit.js";
import {
  getSession,
  revokeSession,
  type SessionIdentity,
} from "../../../orchestrator/api-client.js";
import { Store } from "../../store/index.js";

/**
 * What the other tabs can be told about the session.
 */
type SessionChange = "signed-in" | "signed-out";

/**
 * Everything about the signed-in session of one project. The business logic is here. Holding the
 * data is left to a generic {@link Store}.
 */
export class Session {
  private readonly project: ZitadelProject;

  private readonly store: Store<SessionIdentity | null, SessionChange>;

  /**
   * @param project - The project whose session this is.
   */
  constructor(project: ZitadelProject) {
    this.project = project;
    this.store = new Store({
      fetch: async () => {
        try {
          return await getSession(getClient(project), project);
        } catch (error) {
          if (error instanceof AuthUnauthorizedError || error instanceof SessNotFoundError) {
            return null;
          }
          throw error;
        }
      },
      plugins: [Store.broadcast<SessionChange>(`zitadel-session:${project.projectId}`)],
    });
  }

  /**
   * Who is signed in, as a nanostores atom. `data` is `null` when nobody is.
   */
  get user() {
    return this.store.snapshot;
  }

  /**
   * Signs in.
   *
   * @param exchange - Turns the finished login into the session cookie.
   */
  signIn(exchange: () => Promise<void>): Promise<void> {
    return this.store.mutate(exchange, "signed-in");
  }

  /**
   * Signs out, lets the page react, and then goes to `redirectTo` if there is one.
   *
   * @param options - Where to go afterwards.
   */
  async signOut(options: { readonly redirectTo?: string } = {}): Promise<void> {
    await this.store.mutate(async () => {
      await revokeSession(getClient(this.project), this.project);
      await emit(document, "zitadel-signout", {}, { waitForListeners: true });
    }, "signed-out");
    if (options.redirectTo) {
      window.location.assign(options.redirectTo);
    }
  }
}
