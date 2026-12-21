import type { Readable } from "svelte/store";

import type {
  ZitadelActionsOf,
  ZitadelResourceKind,
  ZitadelResourceRefresh,
  ZitadelResourceResult,
  ZitadelResourceSnapshots,
  ZitadelSessionSnapshot,
  ZitadelUserSnapshot,
} from "@zitadel/sdk-core/session";

/**
 * The state {@link useSession} holds: the session snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `session`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelSessionSnapshot}. The session never carries a token, because the
 * token is an `HttpOnly` cookie that client code cannot read.
 */
export type ZitadelSessionResult = ZitadelResourceResult<ZitadelSessionSnapshot>;

/**
 * The state {@link useUser} holds: the user snapshot and a way to read it again.
 *
 * The snapshot part is `status`, `user`, `error` and `isRefreshing`, documented on
 * {@link ZitadelUserSnapshot}. The user never carries a token.
 */
export type ZitadelUserResult = ZitadelResourceResult<ZitadelUserSnapshot>;

/**
 * What a resource hook returns in Svelte: a readable store of the snapshot, the way to read it
 * again, and the actions of the resource. The actions are spread beside `refresh`, so the store
 * reads as `profile.update(...)` or `consents.remove(id)`.
 *
 * A resource with no actions has none: its store is the readable and `refresh` alone. Each action
 * refreshes the reads it changes on success, so the store updates without a page load.
 *
 * @typeParam K - The resource, such as `myProfile` or `myConsents`.
 */
export type ZitadelBoundResource<K extends ZitadelResourceKind> = Readable<
  ZitadelResourceResult<ZitadelResourceSnapshots[K], ZitadelActionsOf<K>>
> &
  ZitadelResourceRefresh<ZitadelResourceSnapshots[K]> &
  ZitadelActionsOf<K>;
