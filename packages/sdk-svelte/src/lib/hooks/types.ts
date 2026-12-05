import type {
  ZitadelResourceResult,
  ZitadelSessionSnapshot,
  ZitadelUserSnapshot,
} from "@zitadel/sdk-core/session";

/**
 * The state {@link zitadelSession} holds: the session snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `session`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelSessionSnapshot}. The session never carries a token, because the
 * token is an `HttpOnly` cookie that client code cannot read.
 */
export type ZitadelSessionResult = ZitadelResourceResult<ZitadelSessionSnapshot>;

/**
 * The state {@link zitadelUser} holds: the user snapshot and a way to read it again.
 *
 * The snapshot part is `status`, `user`, `error` and `isRefreshing`, documented on
 * {@link ZitadelUserSnapshot}. The user never carries a token.
 */
export type ZitadelUserResult = ZitadelResourceResult<ZitadelUserSnapshot>;
