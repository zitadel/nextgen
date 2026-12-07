import type { ZitadelBindableStore } from "../hooks/resource-binding.js";
import type { ZitadelResourceSnapshot, ZitadelResourceStore } from "./define.js";

/**
 * Adapts a resource store to the store shape every framework binding reads.
 *
 * The binding subscribes with `listen`, so the first subscriber starts the read and no listener is
 * called with a stale value on attach. The server snapshot is always `loading`, which matches the
 * SSR rule the session hooks follow.
 *
 * @typeParam T - The data the read returns.
 * @param store - The resource store to adapt.
 * @returns A store a framework hook can bind with `bindResource`.
 *
 * @example
 * ```ts
 * import { bindableResource, selfStores } from "@zitadel/sdk-core/session";
 *
 * const passkeys = bindableResource(selfStores.listMyPasskeys());
 * ```
 */
export function bindableResource<T>(
  store: ZitadelResourceStore<T>,
): ZitadelBindableStore<ZitadelResourceSnapshot<T>> {
  const loading: ZitadelResourceSnapshot<T> = { status: "loading", data: null, error: null };
  return {
    getSnapshot: () => store.get(),
    getServerSnapshot: () => loading,
    subscribe: (listener) => store.$state.listen(() => listener()),
    refresh: () => store.refresh(),
  };
}
