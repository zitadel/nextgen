import type { QRL } from "@qwik.dev/core";
import type {
  ZitadelActionsOf,
  ZitadelResourceKind,
  ZitadelResourceResult,
  ZitadelResourceSnapshots,
  ZitadelSessionSnapshot,
  ZitadelUserSnapshot,
} from "@zitadel/sdk-core/session";

/**
 * The state {@link useSession} returns: the session snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `session`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelSessionSnapshot}. Read them in the component's JSX or in a `track`
 * call, and Qwik updates what depends on them when a read finishes. Do not destructure the result
 * before the JSX, because a copied value no longer updates. The session never carries a token,
 * because the token is an `HttpOnly` cookie that client code cannot read.
 */
export type ZitadelSessionResult = ZitadelResourceResult<ZitadelSessionSnapshot>;

/**
 * The state {@link useUser} returns: the user snapshot and a way to read it again.
 *
 * The snapshot part is `status`, `user`, `error` and `isRefreshing`, documented on
 * {@link ZitadelUserSnapshot}. The user never carries a token.
 */
export type ZitadelUserResult = ZitadelResourceResult<ZitadelUserSnapshot>;

/**
 * The actions of a resource, each one wrapped as a QRL, so a component passes it to an event
 * handler such as `onClick$`. The action keeps its parameters and its promise.
 *
 * @typeParam K - The resource, such as `myConsents`. A resource with no actions has none.
 */
export type ZitadelResourceActionQrls<K extends ZitadelResourceKind> = {
  [N in keyof ZitadelActionsOf<K>]: QRL<ZitadelActionsOf<K>[N]>;
};

/**
 * What a resource hook returns in Qwik: the snapshot's fields as a store, `refresh`, and a QRL for
 * each action of the resource.
 *
 * @typeParam K - The resource, such as `myProfile` or `myConsents`.
 */
export type ZitadelQrlResource<K extends ZitadelResourceKind> = ZitadelResourceResult<
  ZitadelResourceSnapshots[K]
> &
  ZitadelResourceActionQrls<K>;
