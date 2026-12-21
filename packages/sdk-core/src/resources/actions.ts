import { SessNotFoundError } from "@zitadel/api/generated/errors";
import { HttpUnauthorizedError } from "@zitadel/api/runtime/fetch";

import { getApi, getZitadelConfig, type ZitadelApi, type ZitadelProject } from "../config.js";
import { sessionStore } from "../hooks/session-store.js";
import { onPage } from "../hooks/store.js";
import { ZitadelRuntimeError } from "../runtime-error.js";
import { signOut } from "../sign-out.js";
import { refreshSelfStores, SELF_READ_INIT } from "./me.js";

/**
 * The header the session-bound CSRF token travels in. Every write of a signed-in user carries it.
 */
const CSRF_HEADER = "X-Zitadel-CSRF";

/**
 * The header a bearer token travels in.
 */
const AUTHORIZATION_HEADER = "Authorization";

/**
 * An empty `Authorization` header. The client sends the project's publishable key as the bearer on
 * every request that sets no `Authorization` header of its own, and a route that also accepts a
 * bearer, such as ending a session, answers `403` to that key instead of using the session cookie.
 * An account write belongs to the cookie, so it sets the header empty and the client leaves it be.
 */
const NO_BEARER = "";

/**
 * The options of `remove()` on a passkey list.
 *
 * @example
 * ```ts
 * const options: ZitadelRemovePasskeyOptions = { authAttemptId: attempt.id };
 * ```
 */
export interface ZitadelRemovePasskeyOptions {
  /**
   * The auth attempt in which the user verified another of their passkeys. When unset, the session
   * must have signed in within the last 15 minutes, or the call fails.
   */
  authAttemptId?: string;
}

/**
 * The actions of `useMyPasskeys()`. Each one refreshes every passkey list on the page on success.
 */
export interface ZitadelPasskeyActions {
  /**
   * Renames one of the signed-in user's passkeys.
   *
   * @param id - The passkey's id, from the list.
   * @param name - The new name.
   * @returns The renamed passkey.
   * @throws `ZitadelRuntimeError`, with `E_ZITADEL_NO_BROWSER` on a server,
   * `E_ZITADEL_ACTION_NO_PROJECT` before `configureZitadel()`,
   * `E_ZITADEL_ACTION_INVALID_ARGUMENT` for an empty `id` or `name`,
   * `E_ZITADEL_ACTION_UNAUTHENTICATED` when nobody is signed in, or
   * `E_ZITADEL_ACTION_FAILED` when the server refuses (the `cause` says why).
   *
   * @example
   * ```ts
   * await passkeys.rename(passkey.id, "Work laptop");
   * ```
   */
  rename(id: string, name: string): Promise<Awaited<ReturnType<ZitadelApi["updateMyPasskey"]>>>;
  /**
   * Removes one of the signed-in user's passkeys. The server ends the user's other sessions and
   * revokes the user's personal access tokens, so the session and access token lists refresh too.
   *
   * @param id - The passkey's id, from the list.
   * @param options - The auth attempt that proves the removal, when the sign-in is not recent.
   * @throws `ZitadelRuntimeError`, with the codes of `rename()`.
   *
   * @example
   * ```ts
   * await passkeys.remove(passkey.id);
   * ```
   */
  remove(id: string, options?: ZitadelRemovePasskeyOptions): Promise<void>;
}

/**
 * The actions of `useMySessions()`.
 */
export interface ZitadelSessionActions {
  /**
   * Signs the user out of one of their sessions, such as another device, and refreshes every
   * session list on the page. A session that is already gone counts as success. Ending the session
   * of this page signs this page out too.
   *
   * @param id - The session's id, from the list.
   * @throws `ZitadelRuntimeError`, with the codes of `ZitadelPasskeyActions.rename`.
   *
   * @example
   * ```ts
   * await sessions.signOut(session.id);
   * ```
   */
  signOut(id: string): Promise<void>;
}

/**
 * The action of a list whose entries the user removes one by one: `useMyConsents()` and
 * `useMyAccessTokens()`.
 */
export interface ZitadelRemoveAction {
  /**
   * Removes one entry and refreshes every list of that kind on the page.
   *
   * @param id - The entry's id, from the list.
   * @throws `ZitadelRuntimeError`, with the codes of `ZitadelPasskeyActions.rename`.
   *
   * @example
   * ```ts
   * await consents.remove(consent.id);
   * ```
   */
  remove(id: string): Promise<void>;
}

/**
 * The action of `useMyProfile()`.
 */
export interface ZitadelProfileActions {
  /**
   * Changes the signed-in user's own attributes and refreshes every profile on the page. Only the
   * given keys change: an object merges, and `null` deletes an attribute.
   *
   * @param fields - The changed attributes. It must hold at least one key.
   * @returns The user as the server stored it.
   * @throws `ZitadelRuntimeError`, with the codes of `ZitadelPasskeyActions.rename`.
   *
   * @example
   * ```ts
   * await profile.update({ name: "Ada Lovelace" });
   * ```
   */
  update(
    fields: Readonly<Record<string, unknown>>,
  ): Promise<Awaited<ReturnType<ZitadelApi["updateMyUser"]>>>;
}

/**
 * The write context one action runs in.
 */
interface WriteContext {
  api: ZitadelApi;
  projectId: string;
  init: RequestInit;
}

/**
 * Refuses an account action that runs on a server, before anything is sent.
 *
 * @throws `ZitadelRuntimeError` with `E_ZITADEL_NO_BROWSER`.
 */
function needBrowser(): void {
  if (!onPage()) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_NO_BROWSER",
      "An account action changes the browser's own account; on a server, call the API with your own credentials.",
    );
  }
}

/**
 * Runs one write of the signed-in user. It reads the session's CSRF token, runs the write with the
 * session cookie and the token, reads again the stores of the kinds the write changes, and turns a
 * failure into a `ZitadelRuntimeError`.
 *
 * @param refreshes - The reads whose stores to read again on success.
 * @param run - The write.
 * @returns What the write answered.
 * @throws `ZitadelRuntimeError` as the actions document.
 */
async function write<T>(
  refreshes: Parameters<typeof refreshSelfStores>[0],
  run: (context: WriteContext) => Promise<T>,
): Promise<T> {
  needBrowser();
  const project = getZitadelConfig();
  if (!project?.projectId) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_ACTION_NO_PROJECT",
      "No project id is known: call configureZitadel() before an account action.",
    );
  }
  const result = await attempt(project, run);
  await refreshSelfStores(refreshes);
  return result;
}

/**
 * Runs one write with the session's CSRF token, and turns every failure into the
 * `ZitadelRuntimeError` the actions document.
 *
 * @param project - The configured project, with its id.
 * @param run - The write.
 * @returns What the write answered.
 * @throws `ZitadelRuntimeError`.
 */
async function attempt<T>(
  project: ZitadelProject,
  run: (context: WriteContext) => Promise<T>,
): Promise<T> {
  const { projectId } = project;
  try {
    const api = getApi(project);
    const { csrf_token } = await api.getMySessionCsrfToken(projectId, SELF_READ_INIT);
    return await run({
      api,
      projectId,
      init: {
        ...SELF_READ_INIT,
        headers: { [CSRF_HEADER]: csrf_token, [AUTHORIZATION_HEADER]: NO_BEARER },
      },
    });
  } catch (error) {
    throw failure(error);
  }
}

/**
 * Maps what a write rejected with to the error an action throws. An error of the SDK passes through.
 *
 * @param error - What the write rejected with.
 * @returns The error to throw.
 */
function failure(error: unknown): ZitadelRuntimeError {
  if (error instanceof ZitadelRuntimeError) {
    return error;
  }
  if (error instanceof HttpUnauthorizedError) {
    return new ZitadelRuntimeError("E_ZITADEL_ACTION_UNAUTHENTICATED", "Nobody is signed in.", {
      cause: error,
    });
  }
  return new ZitadelRuntimeError(
    "E_ZITADEL_ACTION_FAILED",
    "The change was refused or could not be sent. Please try again.",
    { cause: error },
  );
}

/**
 * Refuses an empty argument before anything is sent.
 *
 * @param name - The argument's name, for the message.
 * @param value - The argument.
 * @throws `ZitadelRuntimeError` with `E_ZITADEL_ACTION_INVALID_ARGUMENT` when it is empty.
 */
function needText(name: string, value: string): void {
  if (typeof value !== "string" || value.trim() === "") {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_ACTION_INVALID_ARGUMENT",
      `${name} must be a non-empty string.`,
    );
  }
}

/**
 * Builds the actions of `useMyPasskeys()`.
 *
 * @returns The actions.
 *
 * @internal
 */
export function passkeyActions(): ZitadelPasskeyActions {
  return {
    rename: async (id, name) => {
      needText("id", id);
      needText("name", name);
      return write(["listMyPasskeys"], ({ api, projectId, init }) => {
        return api.updateMyPasskey(projectId, id, { name }, init);
      });
    },
    remove: async (id, options) => {
      needText("id", id);
      await write(
        ["listMyPasskeys", "listMySessions", "listMyPersonalAccessTokens"],
        ({ api, projectId, init }) => {
          const query = options?.authAttemptId
            ? { auth_attempt_id: options.authAttemptId }
            : undefined;
          return api.deleteMyPasskey(projectId, id, query, init);
        },
      );
    },
  };
}

/**
 * Builds the actions of `useMySessions()`.
 *
 * @returns The actions.
 *
 * @internal
 */
export function sessionActions(): ZitadelSessionActions {
  return {
    signOut: async (id) => {
      needText("id", id);
      const own = await write(["listMySessions"], async ({ api, projectId, init }) => {
        try {
          await api.revokeSession(projectId, id, init);
        } catch (error) {
          if (!isNotFound(error)) {
            throw error;
          }
        }
        return endedOwnSession(api, projectId);
      });
      // Ending this page's own session signs the page out: the event and the other tabs hear of it.
      await (own ? signOut() : sessionStore().refresh());
    },
  };
}

/**
 * Tells whether the session of this browser is gone, which is so when the server no longer knows
 * who is calling.
 *
 * @param api - The API client.
 * @param projectId - The configured project.
 * @returns `true` when the browser's own session has ended.
 */
function endedOwnSession(api: ZitadelApi, projectId: string): Promise<boolean> {
  return api.getMySession(projectId, SELF_READ_INIT).then(
    () => false,
    (error: unknown) => error instanceof HttpUnauthorizedError,
  );
}

/**
 * Builds the actions of `useMyConsents()`.
 *
 * @returns The actions.
 *
 * @internal
 */
export function consentActions(): ZitadelRemoveAction {
  return {
    remove: async (id) => {
      needText("id", id);
      await write(["listMyConsents"], ({ api, projectId, init }) => {
        return api.revokeMyConsent(projectId, id, init);
      });
    },
  };
}

/**
 * Builds the actions of `useMyAccessTokens()`.
 *
 * @returns The actions.
 *
 * @internal
 */
export function accessTokenActions(): ZitadelRemoveAction {
  return {
    remove: async (id) => {
      needText("id", id);
      await write(["listMyPersonalAccessTokens"], ({ api, init }) => {
        return api.revokeMyPersonalAccessToken(id, init);
      });
    },
  };
}

/**
 * Builds the actions of `useMyProfile()`.
 *
 * @returns The actions.
 *
 * @internal
 */
export function profileActions(): ZitadelProfileActions {
  return {
    update: async (fields) => {
      if (!fields || typeof fields !== "object" || Object.keys(fields).length === 0) {
        throw new ZitadelRuntimeError(
          "E_ZITADEL_ACTION_INVALID_ARGUMENT",
          "fields must hold at least one attribute.",
        );
      }
      const user = await write(["getMyUser"], ({ api, projectId, init }) => {
        return api.updateMyUser(projectId, { attributes: { ...fields } }, init);
      });
      // The session shows the user's display name and identifier, so it reads again too.
      await sessionStore().refresh();
      return user;
    },
  };
}

/**
 * Whether an API failure says the session does not exist. A `404` for an unknown route is not this.
 *
 * @param error - The error a call rejected with.
 * @returns `true` for the `sess.not_found` answer.
 */
function isNotFound(error: unknown): boolean {
  return error instanceof SessNotFoundError;
}
