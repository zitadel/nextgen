import { $, useStore, useVisibleTask$ } from "@qwik.dev/core";
import {
  type ZitadelResourceOptions,
  requireHookContext,
  sessionStore,
  userStore,
} from "@zitadel/sdk-core/session";
import type { ZitadelSessionResult, ZitadelUserResult } from "./types.js";

/**
 * The store lookup of each resource, by kind.
 *
 * A QRL can capture only serializable values, so a hook names its resource by kind and the
 * browser-only task and `refresh` look the store up here. It is the one place where Qwik differs
 * from the other SDKs, which pass the lookup function itself.
 */
const RESOURCES = {
  session: sessionStore,
  user: userStore,
} as const;

/**
 * What each kind of resource returns.
 */
interface BoundResources {
  session: ZitadelSessionResult;
  user: ZitadelUserResult;
}

/**
 * Binds one resource store to Qwik, in the shape every hook of this SDK shares.
 *
 * Each hook is one call of it, so the hooks cannot drift apart. In order it runs the guard
 * (`requireHookContext`), looks the store up for the options as passed, builds the framework's
 * state from the store's initial snapshot, subscribes, takes `refresh` from the store, registers
 * the cleanup and returns the result. The store is looked up again inside the browser-only task and inside
 * `refresh`, because a QRL cannot capture it.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param kind - Which resource to bind, such as `session`.
 * @param options - Which project and proxy path to read; they fall back to `configureZitadel`.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 * @throws {ZitadelRuntimeError} With the code `E_ZITADEL_HOOK_OUTSIDE_COMPONENT` when the hook
 *   runs where the framework cannot clean up after it.
 */
export function bindResource<K extends keyof BoundResources>(
  hook: string,
  kind: K,
  options: ZitadelResourceOptions,
): BoundResources[K] {
  requireHookContext(hook);
  const store = RESOURCES[kind](options);
  const initial = store.getServerSnapshot();
  const state = useStore<BoundResources[K]>({ ...initial } as BoundResources[K], { deep: false });
  // biome-ignore lint/correctness/noQwikUseVisibleTask: the subscription must start in the browser only, so the server render stays `loading` and reads nothing.
  useVisibleTask$(
    ({ cleanup }) => {
      const resource = RESOURCES[kind](options);
      const update = (): void => {
        Object.assign(state, resource.getSnapshot());
      };
      const unsubscribe = resource.subscribe(update);
      update();
      cleanup(unsubscribe);
    },
    { strategy: "document-ready" },
  );
  const refresh = $(() => RESOURCES[kind](options).refresh());
  if (state.refresh === undefined) {
    state.refresh = refresh as BoundResources[K]["refresh"];
  }
  return state;
}
