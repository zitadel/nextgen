import { getClient, type ZitadelProject } from "@zitadel/api/config";
import { AuthUnauthorizedError, SessNotFoundError } from "@zitadel/api/generated/errors";
import type { ZitadelClient } from "@zitadel/api/runtime/client";

import { SessionState } from "./session-state.js";
import { getSession, revokeSession } from "../orchestrator/api-client.js";

/**
 * The project a session belongs to. `platform` marks the platform's own session.
 */
export type SessionProject = ZitadelProject & { readonly platform?: boolean };

/**
 * The server calls for one project's session. It keeps no state.
 */
export class SessionApi {
  private readonly project: SessionProject;

  private readonly client: ZitadelClient;

  /**
   * @param project - The project whose session to talk about.
   * @param timeoutMs - How long one request may take before it fails.
   */
  constructor(project: SessionProject, timeoutMs: number) {
    this.project = project;
    this.client = getClient(project).with({ timeoutMs });
  }

  /**
   * Asks the server who is signed in.
   *
   * @returns The state the server's answer amounts to.
   * @throws When the server gave no answer about the session.
   */
  async read(): Promise<SessionState> {
    try {
      const session = await getSession(this.client, this.project);
      if (session === null) {
        return SessionState.otherProject;
      }
      return session.user_id ? SessionState.authenticated(session) : SessionState.signedOut;
    } catch (error) {
      if (error instanceof AuthUnauthorizedError || error instanceof SessNotFoundError) {
        return SessionState.signedOut;
      }
      throw error;
    }
  }

  /**
   * Asks the server to end the session.
   *
   * @returns `true` when a session was ended, `false` when there was none.
   * @throws When the server could not end it.
   */
  revoke(): Promise<boolean> {
    return revokeSession(this.client, this.project);
  }
}
