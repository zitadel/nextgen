import type { Signal } from "@angular/core";
import type { ZitadelSessionSnapshot } from "@zitadel/sdk-core/session";

/**
 * The state {@link injectSession} returns: the session snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `session`, `error` and `isRefreshing`, each a
 * read-only signal. They are documented on {@link ZitadelSessionSnapshot}. The session never carries
 * a token, because the token is an `HttpOnly` cookie that client code cannot read.
 */
export type ZitadelSessionResult = {
  readonly [K in keyof ZitadelSessionSnapshot]: Signal<ZitadelSessionSnapshot[K]>;
} & {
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
