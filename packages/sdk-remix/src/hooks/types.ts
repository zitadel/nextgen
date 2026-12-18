import type { Handle } from "remix/component";

import type {
  ZitadelResourceResult,
  ZitadelSessionSnapshot,
  ZitadelUserSnapshot,
} from "@zitadel/sdk-core/session";

/**
 * The part of a Remix component's `handle` that the hooks of this SDK use.
 *
 * `update` schedules the next render, `queueTask` runs work once the component is in the DOM, and
 * `signal` aborts when the component is removed, which is when a hook stops listening to its store.
 * Any component handle satisfies it, whatever props the component declares, so a hook is called
 * with the handle a component receives, as its first argument.
 *
 * @example
 * ```tsx
 * import type { Handle } from "remix/component";
 * import { useSession, type ZitadelRemixHandle } from "@zitadel/sdk-remix";
 *
 * function describe(handle: ZitadelRemixHandle) {
 *   return useSession(handle);
 * }
 * ```
 */
export type ZitadelRemixHandle = Pick<Handle, "queueTask" | "signal" | "update">;

/**
 * The state {@link useSession} returns: the session snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `session`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelSessionSnapshot}. Read them by property access during render, so that
 * `session.status` stays current on every render; do not destructure them, because that reads them
 * once. The session never carries a token, because the token is an `HttpOnly` cookie that client
 * code cannot read.
 */
export type ZitadelSessionResult = ZitadelResourceResult<ZitadelSessionSnapshot>;

/**
 * The state {@link useUser} returns: the user snapshot and a way to read it again.
 *
 * The snapshot part is `status`, `user`, `error` and `isRefreshing`, documented on
 * {@link ZitadelUserSnapshot}. Read them through the result during render, as in `user.status`, so
 * the read stays current. The user never carries a token.
 */
export type ZitadelUserResult = ZitadelResourceResult<ZitadelUserSnapshot>;
