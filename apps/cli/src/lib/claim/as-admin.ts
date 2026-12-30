import { createZitadelClient } from "@/lib/backend";
import { CSRF_HEADER } from "@/lib/backend/transport";
import { Runtime } from "@/lib/runtime";
import { AdminSession, LocalRuntime, ZitadelRuntime } from "@/lib/server";

import { ownerTeams } from "./owner-team";

/**
 * How long to wait for the runtime document that says whether the server hosts the platform.
 */
const PLATFORM_RUNTIME_TIMEOUT_MS = 1500;

/** The team a project was attached to, and when. */
export type ProjectOwner = { team_id: string; claimed_at: string };

/**
 * What attaching a new project to a local server's admin came to: the server
 * is not a local one that hosts the platform, no local admin was found for it,
 * or the project now belongs to the admin's team.
 */
export type LocalOwnership =
  | { readonly kind: "not-local" }
  | { readonly kind: "no-admin" }
  | ({ readonly kind: "attached"; readonly email: string } & ProjectOwner);

/**
 * Attaches a freshly created project to a local server's admin team, through
 * the same endpoints `zitadel claim` and the console use: `claim/init` with the
 * project secret, then `claim/complete` with the admin's session cookie.
 */
export class AdminClaim {
  private readonly serverUrl: string;
  private readonly signal: AbortSignal;
  private readonly sessionCookie: () => Promise<string>;
  private readonly sessionRequest: (headers?: Record<string, string>) => RequestInit;

  /**
   * @param serverUrl - The project's server.
   * @param signal - Cancels the requests.
   * @param sessionCookie - Gives the admin's session cookie on that server.
   * @param sessionRequest - Gives the request options a local admin's call carries, with `headers` added.
   */
  constructor(
    serverUrl: string,
    signal: AbortSignal,
    sessionCookie: () => Promise<string>,
    sessionRequest: (headers?: Record<string, string>) => RequestInit,
  ) {
    this.serverUrl = serverUrl;
    this.signal = signal;
    this.sessionCookie = sessionCookie;
    this.sessionRequest = sessionRequest;
  }

  /**
   * Attaches a new project to the admin of the local server it was created on,
   * so the local console lists it and `zitadel claim` has nothing left to do.
   *
   * @remarks
   * Only a local server that hosts the platform plane can complete a claim:
   * `platform.bootstrap_project` pins its default project to the well-known
   * one, and its public runtime document says so. That document fails closed:
   * unreadable, absent or hanging (past a short timeout) reads as no platform.
   * A server started by hand has no local admin anywhere, hence `no-admin`.
   * The team is the first one the admin is an admin of, made here when they
   * have none.
   *
   * @param input - Where the run is, the server, the new project and the run's signal.
   * @returns What came of it.
   * @throws When the admin's credential cannot be read or the claim fails.
   */
  static async attachOnLocalServer(input: {
    cwd: string;
    server: string;
    project: { id: string; project_secret: string };
    signal: AbortSignal;
  }): Promise<LocalOwnership> {
    const { cwd, server, project, signal } = input;
    const isLocal = ZitadelRuntime.fromUrl(server).kind === "local";
    if (!isLocal || !(await LocalRuntime.readPlatform(server, PLATFORM_RUNTIME_TIMEOUT_MS))) {
      return { kind: "not-local" };
    }
    const admin = await LocalRuntime.findAdminFor(cwd, server);
    if (!admin) {
      return { kind: "no-admin" };
    }
    const recordedServer = LocalRuntime.urlOf(Number(new URL(server).port) || 80);
    const session = new AdminSession(recordedServer, admin, signal);
    const owner = await new AdminClaim(
      recordedServer,
      signal,
      () => {
        return session.cookie();
      },
      (headers) => {
        return session.request(headers);
      },
    ).attach({ projectId: project.id, projectSecret: project.project_secret });
    return { kind: "attached", email: admin.email, ...owner };
  }

  /**
   * @param project - The project and its secret.
   * @returns The team the project now belongs to.
   */
  async attach(project: { projectId: string; projectSecret: string }): Promise<ProjectOwner> {
    const { projectId, projectSecret } = project;
    const { serverUrl, signal } = this;

    const { challenge_id } = await createZitadelClient({
      userAgent: Runtime.current().userAgent(),
      baseUrl: serverUrl,
      token: projectSecret,
      signal,
    }).createProjectClaim(projectId, this.sessionRequest());

    // claim/complete authenticates by the admin's session cookie, not a bearer
    // token, so this client carries none. As a cookie-authenticated write it
    // also needs the session's CSRF token (ADR 053 §5), which the same cookie
    // reads from GET /platform/sessions/me/csrf.
    const cookie = await this.sessionCookie();
    const client = createZitadelClient({
      userAgent: Runtime.current().userAgent(),
      baseUrl: serverUrl,
      signal,
    });
    const { csrf_token } = await client.getMyPlatformSessionCsrfToken(
      this.sessionRequest({ cookie }),
    );
    const write = this.sessionRequest({ cookie, [CSRF_HEADER]: csrf_token });
    const [team] = await ownerTeams(
      client,
      async () => {
        return write;
      },
      this.sessionRequest({ cookie }),
    );
    const { team_id, claimed_at } = await client.completeProjectClaim(
      projectId,
      { challenge_id, team_id: team.id },
      write,
    );

    return { team_id, claimed_at };
  }
}
