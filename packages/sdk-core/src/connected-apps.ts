import type {
  ListMyConsents200,
  ListMyConsents200ConsentsItem,
} from "@zitadel/api/generated/model";

import { getZitadelConfig } from "./config.js";
import { CSRF_HEADER, readCsrfToken } from "./csrf.js";
import {
  type ErrorEnvelope,
  isSignedOutAnswer,
  proxyApiBase,
  readErrorEnvelope,
} from "./proxy-request.js";
import { ZitadelRuntimeError } from "./runtime-error.js";
import type { ZitadelGetSessionOptions } from "./session-read.js";

/**
 * An app that the signed-in user connected to their account: a client they let act for them.
 *
 * A client becomes connected when the user answers its consent step at sign-in. The server keeps
 * one consent per client and API, so a client that asked for two APIs holds two. This is all of
 * them as one app: the scopes of every consent, and when the first was given. Revoking it with
 * {@link revokeMyConnectedApp} ends every one, because a consent left behind would let the client
 * skip the consent step at its next sign-in.
 *
 * Show {@link ZitadelConnectedApp.clientId} as the name of the app: the API has no other name for
 * a client.
 *
 * @example
 * ```ts
 * import { listMyConnectedApps, type ZitadelConnectedApp } from "@zitadel/sdk-core/session";
 *
 * const apps: readonly ZitadelConnectedApp[] = await listMyConnectedApps();
 * const labels = apps.map((app) => `${app.clientId}: ${app.scopes.join(" ")}`);
 * ```
 */
export interface ZitadelConnectedApp {
  /**
   * The client the user connected, which {@link revokeMyConnectedApp} takes: the client ID of an
   * application, or the `https` URL of the client's metadata document for a client that
   * registered itself that way.
   */
  readonly clientId: string;

  /**
   * The scopes the user granted the client, across every API it asked for, as the server names
   * them, for example `user.read` or `offline_access`.
   */
  readonly scopes: readonly string[];

  /**
   * When the user first answered the client's consent step, as an ISO 8601 string, so
   * `new Date(app.connectedAt)` reads it.
   */
  readonly connectedAt: string;
}

/**
 * The options of {@link listMyConnectedApps}.
 *
 * `proxyPath` and `projectId` work as for {@link ZitadelGetSessionOptions}, and fall back to what
 * `configureZitadel` configured on the page.
 *
 * @example
 * ```ts
 * const options: ZitadelListMyConnectedAppsOptions = { projectId: "296547382910273" };
 * ```
 */
export interface ZitadelListMyConnectedAppsOptions extends ZitadelGetSessionOptions {}

/**
 * The options of {@link revokeMyConnectedApp}.
 *
 * `proxyPath` and `projectId` work as for {@link ZitadelGetSessionOptions}, and fall back to what
 * `configureZitadel` configured on the page.
 *
 * @example
 * ```ts
 * const options: ZitadelRevokeMyConnectedAppOptions = { projectId: "296547382910273" };
 * ```
 */
export interface ZitadelRevokeMyConnectedAppOptions extends ZitadelGetSessionOptions {}

/**
 * The most consents one page asks for, the API's maximum.
 */
const PAGE_SIZE = 100;

/**
 * The most pages one read follows, so a server that keeps answering with a page token cannot keep
 * the browser reading forever. At a hundred consents a page, it is ten thousand.
 */
const MAX_PAGES = 100;

/**
 * Lists the apps that the signed-in user connected to their account, so an app can show its users
 * which clients act for them.
 *
 * It reads every consent of the user from the same-origin
 * `{proxyPath}/api/v1/users/me/consents?project_id=...`, page by page, with credentials and
 * `cache: "no-store"`. The browser sends the session cookie through the app's proxy, so the answer
 * is the server's. It returns one {@link ZitadelConnectedApp} per client, the last answered first.
 *
 * It needs a project id, from `options.projectId` or `configureZitadel`. The server then answers
 * only for a session of that project, so an app does not list the consents of the console's
 * session on the same host.
 *
 * It runs in the browser only: on a server it throws, because the session cookie is not there.
 *
 * @param options - The proxy path and project id; see {@link ZitadelListMyConnectedAppsOptions}.
 * @returns The user's connected apps, one per client.
 * @throws {ZitadelRuntimeError} With the code `E_ZITADEL_SESSION_NO_BROWSER` when called on a
 * server, `E_ZITADEL_CONFIG` without a project id, `E_ZITADEL_SIGNED_OUT` when no user of the
 * project is signed in, and `E_ZITADEL_CONNECTED_APPS_READ_FAILED` for any other failed answer,
 * such as a misrouted proxy.
 *
 * @example
 * ```ts
 * import { listMyConnectedApps } from "@zitadel/sdk-core/session";
 *
 * const apps = await listMyConnectedApps({ projectId: "296547382910273" });
 * for (const app of apps) {
 *   console.log(app.clientId, app.scopes.join(" "));
 * }
 * ```
 */
export async function listMyConnectedApps(
  options: ZitadelListMyConnectedAppsOptions = {},
): Promise<readonly ZitadelConnectedApp[]> {
  const { base, projectId } = sessionTarget("listMyConnectedApps", options);
  const consents = await readConsents(base, projectId, "E_ZITADEL_CONNECTED_APPS_READ_FAILED");
  return connectedApps(consents);
}

/**
 * Disconnects an app that the signed-in user connected, so that client no longer acts for the user.
 *
 * It reads the user's consents afresh and revokes every one that the client holds, one per API it
 * asked for. Revoking ends every refresh token that the client holds for the user, and the client
 * asks for consent again at its next sign-in. An access token that the client already holds stays
 * valid until it expires, within minutes. The user's sessions stay signed in.
 *
 * Revoking is a write, so it first reads the session's CSRF token from
 * `{proxyPath}/api/v1/sessions/me/csrf`, as sign-out does, and sends it in the `X-Zitadel-CSRF`
 * header of each `DELETE {proxyPath}/api/v1/users/me/consents/{id}`. A consent that is already
 * gone counts as revoked, and so does a client that holds none, for example after a second click.
 * When one revoke fails it throws, and a second call revokes what is left.
 *
 * It runs in the browser only: on a server it throws, because the session cookie is not there.
 *
 * @param clientId - The {@link ZitadelConnectedApp.clientId} that {@link listMyConnectedApps}
 * returned.
 * @param options - The proxy path and project id; see {@link ZitadelRevokeMyConnectedAppOptions}.
 * @returns Nothing, once the client holds no consent of the user.
 * @throws {ZitadelRuntimeError} With the code `E_ZITADEL_SESSION_NO_BROWSER` when called on a
 * server, `E_ZITADEL_CONFIG` without a project id, `E_ZITADEL_SIGNED_OUT` when no user of the
 * project is signed in, and `E_ZITADEL_CONNECTED_APP_REVOKE_FAILED` for any other failed answer.
 *
 * @example
 * ```ts
 * import { listMyConnectedApps, revokeMyConnectedApp } from "@zitadel/sdk-core/session";
 *
 * const [app] = await listMyConnectedApps();
 * if (app) {
 *   await revokeMyConnectedApp(app.clientId);
 * }
 * ```
 */
export async function revokeMyConnectedApp(
  clientId: string,
  options: ZitadelRevokeMyConnectedAppOptions = {},
): Promise<void> {
  const { base, projectId } = sessionTarget("revokeMyConnectedApp", options);
  if (!clientId) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_CONNECTED_APP_REVOKE_FAILED",
      "revokeMyConnectedApp() needs the clientId of an app that listMyConnectedApps() returned.",
    );
  }
  const code = "E_ZITADEL_CONNECTED_APP_REVOKE_FAILED";
  const consents = (await readConsents(base, projectId, code)).filter(
    (consent) => consent.client_id === clientId,
  );
  if (consents.length === 0) {
    return;
  }

  const csrf = await readCsrfToken(base, projectId, {
    cache: "no-store",
    credentials: "include",
    headers: { accept: "application/json" },
  });
  if (csrf.token === undefined) {
    throw failure(
      csrf.response.status,
      csrf.response.ok ? undefined : await readErrorEnvelope(csrf.response),
      `${base}/sessions/me/csrf`,
      code,
    );
  }

  for (const consent of consents) {
    const endpoint = `${base}/users/me/consents/${encodeURIComponent(consent.id)}`;
    const response = await fetch(`${endpoint}?project_id=${encodeURIComponent(projectId)}`, {
      method: "DELETE",
      credentials: "include",
      headers: { accept: "application/json", [CSRF_HEADER]: csrf.token },
    });
    if (response.ok) {
      continue;
    }
    const error = await readErrorEnvelope(response);
    if (response.status === 404 && error?.code === "consent.not_found") {
      continue;
    }
    throw failure(response.status, error, endpoint, code);
  }
}

/**
 * Groups consents by client, in the order they are listed: the last answered first.
 *
 * @param consents - The consents as the API lists them, one per client and API.
 * @returns One app per client, with the scopes of all its consents and the earliest creation.
 */
function connectedApps(consents: readonly ListMyConsents200ConsentsItem[]): ZitadelConnectedApp[] {
  const apps = new Map<string, { scopes: string[]; connectedAt: string }>();
  for (const consent of consents) {
    const app = apps.get(consent.client_id);
    if (!app) {
      apps.set(consent.client_id, { scopes: [...consent.scopes], connectedAt: consent.created_at });
      continue;
    }
    for (const scope of consent.scopes) {
      if (!app.scopes.includes(scope)) {
        app.scopes.push(scope);
      }
    }
    if (Date.parse(consent.created_at) < Date.parse(app.connectedAt)) {
      app.connectedAt = consent.created_at;
    }
  }
  return [...apps].map(([clientId, app]) => ({ clientId, ...app }));
}

/**
 * Reads every consent of the signed-in user, following the page tokens.
 *
 * @param base - The API base on the app's origin.
 * @param projectId - The project the session must belong to.
 * @param code - The error code of the calling helper for a failed answer.
 * @returns The consents, the last answered first.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_SIGNED_OUT` when no user of the project is signed in,
 * and `code` for any other failed answer.
 */
async function readConsents(
  base: string,
  projectId: string,
  code: string,
): Promise<ListMyConsents200ConsentsItem[]> {
  const endpoint = `${base}/users/me/consents`;
  const consents: ListMyConsents200ConsentsItem[] = [];
  let pageToken: string | undefined;
  for (let page = 0; page < MAX_PAGES; page++) {
    const query = new URLSearchParams({ project_id: projectId, limit: String(PAGE_SIZE) });
    if (pageToken) {
      query.set("page_token", pageToken);
    }
    const response = await fetch(`${endpoint}?${query}`, {
      cache: "no-store",
      credentials: "include",
      headers: { accept: "application/json" },
    });
    if (!response.ok) {
      throw failure(response.status, await readErrorEnvelope(response), endpoint, code);
    }
    const answer = (await response.json()) as ListMyConsents200;
    consents.push(...answer.consents);
    if (!answer.next_page_token) {
      return consents;
    }
    pageToken = answer.next_page_token;
  }
  throw new ZitadelRuntimeError(
    code,
    `${endpoint} kept answering with a next page after ${MAX_PAGES} pages.`,
  );
}

/**
 * Checks that a connected-app helper runs where it can, and returns where it calls.
 *
 * @param caller - The name of the helper, for the error message.
 * @param options - The proxy path and project id the caller passed.
 * @returns The API base on the app's origin and the project id.
 * @throws {ZitadelRuntimeError} `E_ZITADEL_SESSION_NO_BROWSER` on a server, and
 * `E_ZITADEL_CONFIG` when no project id is known.
 */
function sessionTarget(
  caller: string,
  options: ZitadelGetSessionOptions,
): { base: string; projectId: string } {
  if (typeof window === "undefined") {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_SESSION_NO_BROWSER",
      `${caller}() runs in the browser, which sends the session cookie through the app's proxy; ` +
        "call it from client code.",
    );
  }
  const projectId = options.projectId || getZitadelConfig()?.projectId;
  if (!projectId) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_CONFIG",
      `${caller}() needs a project id: pass \`projectId\` or call configureZitadel() first.`,
    );
  }
  return { base: proxyApiBase(options.proxyPath), projectId };
}

/**
 * Builds the error for a failed answer: signed out, or the helper's own failure code.
 *
 * @param status - The HTTP status of the answer.
 * @param error - Its error envelope, if it had one.
 * @param endpoint - The URL that answered, for the message.
 * @param code - The code of the helper's own failure.
 * @returns The error to throw.
 */
function failure(
  status: number,
  error: ErrorEnvelope | undefined,
  endpoint: string,
  code: string,
): ZitadelRuntimeError {
  if (isSignedOutAnswer(status, error)) {
    return new ZitadelRuntimeError(
      "E_ZITADEL_SIGNED_OUT",
      `No user of this project is signed in (HTTP ${status} ${error?.code} from ${endpoint}).`,
    );
  }
  const cause = error ? ` (${error.code}: ${error.message})` : "";
  return new ZitadelRuntimeError(code, `HTTP ${status} from ${endpoint}${cause}`);
}
