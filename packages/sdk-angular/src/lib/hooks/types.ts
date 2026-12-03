import type { Signal } from "@angular/core";
import type {
  ZitadelResourceRefresh,
  ZitadelSessionSnapshot,
  ZitadelUserSnapshot,
} from "@zitadel/sdk-core/session";

/**
 * The state {@link injectSession} returns: the session snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `session`, `error` and `isRefreshing`, each a
 * read-only signal. They are documented on {@link ZitadelSessionSnapshot}. The session never
 * carries a token, because the token is an `HttpOnly` cookie that client code cannot read.
 */
export type ZitadelSessionResult = {
  readonly [K in keyof ZitadelSessionSnapshot]: Signal<ZitadelSessionSnapshot[K]>;
} & ZitadelResourceRefresh<ZitadelSessionSnapshot>;

/**
 * The state {@link injectUser} returns: the user snapshot as signals and a way to read it again.
 *
 * The snapshot part is `status`, `user`, `error` and `isRefreshing`, documented on
 * {@link ZitadelUserSnapshot}. Each one is a read-only signal. The user never carries a token.
 */
export type ZitadelUserResult = {
  readonly [K in keyof ZitadelUserSnapshot]: Signal<ZitadelUserSnapshot[K]>;
} & ZitadelResourceRefresh<ZitadelUserSnapshot>;
