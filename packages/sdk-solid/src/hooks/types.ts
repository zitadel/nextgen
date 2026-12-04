import type {
  ZitadelResourceResult,
  ZitadelSessionSnapshot,
  ZitadelUserSnapshot,
} from "@zitadel/sdk-core/session";

/**
 * The state {@link createSession} returns: the session snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `session`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelSessionSnapshot}. Read them by property access, so that
 * `result.status` stays reactive in JSX; do not destructure them, because that reads them once. The
 * session never carries a token, because the token is an `HttpOnly` cookie that client code cannot
 * read.
 */
export type ZitadelSessionResult = ZitadelResourceResult<ZitadelSessionSnapshot>;

/**
 * The state {@link createUser} returns: the user snapshot and a way to read it again.
 *
 * The snapshot part is `status`, `user`, `error` and `isRefreshing`, documented on
 * {@link ZitadelUserSnapshot}. Read them through the result, as in `user.status`, so the read stays
 * reactive. The user never carries a token.
 */
export type ZitadelUserResult = ZitadelResourceResult<ZitadelUserSnapshot>;
