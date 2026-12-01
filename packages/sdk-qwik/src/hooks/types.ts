import type { ZitadelSessionSnapshot, ZitadelUserSnapshot } from "@zitadel/sdk-core/session";

/**
 * The state {@link useSession} returns: the session snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `session`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelSessionSnapshot}. Read them in the component's JSX or in a `track`
 * call, and Qwik updates what depends on them when a read finishes. Do not destructure the result
 * before the JSX, because a copied value no longer updates. The session never carries a token,
 * because the token is an `HttpOnly` cookie that client code cannot read.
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
   * It is a Qwik QRL, so it is serializable and callable from other QRLs and event handlers.
   *
   * @returns The snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelSessionSnapshot>;
};

/**
 * The state {@link useUser} returns: the user snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `user`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelUserSnapshot}. The user never carries a token.
 */
export type ZitadelUserResult = ZitadelUserSnapshot & {
  /**
   * Reads the session again and updates every component that passes the same options.
   *
   * It is a Qwik QRL, so it is serializable and callable from other QRLs and event handlers.
   *
   * @returns The user snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelUserSnapshot>;
};
