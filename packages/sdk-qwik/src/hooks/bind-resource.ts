import {
  $,
  type NoSerialize,
  noSerialize,
  useSignal,
  useStore,
  useVisibleTask$,
} from "@qwik.dev/core";
import {
  type BindableStore,
  createResourceBinding,
  type ResourceBinding,
  requireHookContext,
  sessionStore,
  userStore,
  type ZitadelResourceOptions,
} from "@zitadel/sdk-core/session";
import type { ZitadelSessionResult, ZitadelUserResult } from "./types.js";

/**
 * Whether the code runs inside a component, which is where the framework's hooks work. The probe is a
 * hook call that throws outside a component, so a `false` names the hook in the guard's message.
 *
 * @returns `true` inside a component, `false` outside one.
 */
function insideComponent(): boolean {
  try {
    useSignal();
    return true;
  } catch {
    return false;
  }
}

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
} as const satisfies {
  readonly [K in keyof BoundResources]: (
    options: ZitadelResourceOptions,
  ) => BindableStore<Omit<BoundResources[K], "refresh">>;
};

/**
 * What a bound resource returns, by kind: each snapshot field as a property of a Qwik store, and
 * `refresh` as a QRL.
 */
interface BoundResources {
  session: ZitadelSessionResult;
  user: ZitadelUserResult;
}

/**
 * The store lookup for a kind, typed to that kind's snapshot.
 *
 * @param kind - Which resource's store to look up.
 * @returns The lookup, which takes the options and returns the kind's store.
 */
function storeOf<K extends keyof BoundResources>(
  kind: K,
): (options: ZitadelResourceOptions) => BindableStore<Omit<BoundResources[K], "refresh">> {
  return RESOURCES[kind] as unknown as (
    options: ZitadelResourceOptions,
  ) => BindableStore<Omit<BoundResources[K], "refresh">>;
}

/**
 * Binds one resource store to Qwik, in the shape every hook of this SDK shares.
 *
 * Each hook is one call of it, so the hooks cannot drift apart. In order it runs the guard
 * (`requireHookContext`), looks the store up for the options as passed, builds the framework's
 * state from the store's initial snapshot and `refresh`, subscribes, registers the cleanup and
 * returns the result. The store is looked up again inside the browser-only task and inside
 * `refresh`, because a QRL cannot capture it.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param kind - Which resource to bind, such as `session`.
 * @param options - Which project and proxy path to read; they fall back to `configureZitadel`.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 * @throws Nothing from the guard, which does not apply in Qwik; Qwik's own check rejects
 *   `useStore` and `useVisibleTask$` outside a component.
 */
export function useBindResource<K extends keyof BoundResources>(
  hook: string,
  kind: K,
  options: ZitadelResourceOptions,
): BoundResources[K] {
  requireHookContext(hook, insideComponent());
  const initial = createResourceBinding(storeOf(kind), options).initial;
  // The connected binding, kept out of serialization so only the browser holds it. A QRL cannot
  // capture the binding itself, so `refresh` and the browser-only task each build one from the kind.
  const subscribed = useSignal<NoSerialize<ResourceBinding<object>>>();
  const refresh = $(() => {
    const current = subscribed.value as ResourceBinding<object> | undefined;
    return (current ?? createResourceBinding(storeOf(kind), options)).refresh();
  }) as BoundResources[K]["refresh"];
  const state = useStore<BoundResources[K]>(
    { ...(initial as BoundResources[K]), refresh },
    { deep: false },
  );
  // biome-ignore lint/correctness/noQwikUseVisibleTask: the subscription must start in the browser only, so the server render stays `loading` and reads nothing.
  useVisibleTask$(
    ({ cleanup }) => {
      const binding = createResourceBinding(storeOf(kind), options);
      subscribed.value = noSerialize(binding);
      const update = (snapshot: object): void => {
        Object.assign(state, snapshot);
      };
      const disconnect = binding.connect(update);
      update(binding.snapshot());
      cleanup(disconnect);
    },
    { strategy: "document-ready" },
  );
  return state;
}
