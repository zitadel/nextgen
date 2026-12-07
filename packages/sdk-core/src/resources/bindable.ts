import type { ZitadelBindableStore } from "../hooks/resource-binding.js";
import type { ZitadelResourceSnapshot, ZitadelResourceStore } from "./define.js";

/**
 * The adapter of each store, so every call with the same store returns the same object.
 *
 * A framework hook keys its binding on the adapter's identity, so a new adapter on every render would
 * tear down and rebuild the subscription on every render. A `WeakMap` keeps the store's lifetime
 * unchanged: the adapter goes when the store does.
 */
const adapters = new WeakMap<object, ZitadelBindableStore<unknown>>();

/**
 * Adapts a resource store to the store shape every framework binding reads.
 *
 * The binding subscribes with `listen`, so the first subscriber starts the read and no listener is
 * called with a stale value on attach. The server snapshot is always `loading`, which matches the
 * SSR rule the session hooks follow. Calling it again with the same store returns the same adapter,
 * which keeps a framework hook's subscription stable across renders.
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
  const cached = adapters.get(store);
  if (cached) {
    return cached as ZitadelBindableStore<ZitadelResourceSnapshot<T>>;
  }
  const loading: ZitadelResourceSnapshot<T> = { status: "loading", data: null, error: null };
  const adapter: ZitadelBindableStore<ZitadelResourceSnapshot<T>> = {
    getSnapshot: () => store.get(),
    getServerSnapshot: () => loading,
    subscribe: (listener) => store.$state.listen(() => listener()),
    refresh: () => store.refresh(),
  };
  adapters.set(store, adapter as ZitadelBindableStore<unknown>);
  return adapter;
}
