import type { ZitadelSessionSnapshot, ZitadelUserSnapshot } from "@zitadel/sdk-core/session";

/**
 * The state {@link createSession} returns: the session snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `session`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelSessionSnapshot}. Read them by property access, so that
 * `result.status` stays reactive in JSX; do not destructure them, because that reads them once. The
 * session never carries a token, because the token is an `HttpOnly` cookie that client code cannot
 * read.
 */
export type ZitadelSessionResult = ZitadelSessionSnapshot & {
  /**
   * Reads the session again and updates every component that passes the same options.
   *
   * Call it after your code changes the session, for example from a sign-out handler, to update
   * every component that passes the same options without a page load. It resolves with the snapshot
   * of the newest read, which can be a read that started after this call, and it never rejects. A
   * failed read resolves with a snapshot whose `error` is set, and the earlier answer stays
   * visible.
   *
   * @returns The snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelSessionSnapshot>;
};

/**
 * The state {@link createUser} returns: the user snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `user`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelUserSnapshot}. Read them through the result, as in `user.status`,
 * so the read stays reactive. The user never carries a token.
 */
export type ZitadelUserResult = ZitadelUserSnapshot & {
  /**
   * Reads the session again and updates every component that passes the same options.
   *
   * @returns The user snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelUserSnapshot>;
};
