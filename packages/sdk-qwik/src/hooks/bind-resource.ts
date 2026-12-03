import {
  $,
  type NoSerialize,
  noSerialize,
  type Signal,
  useSignal,
  useStore,
  useTask$,
  useVisibleTask$,
} from "@qwik.dev/core";
import { _getContextEvent } from "@qwik.dev/core/internal";
import {
  type BindableStore,
  createResourceBinding,
  requireHookContext,
  type ResourceBinding,
  sessionStore,
  userStore,
} from "@zitadel/sdk-core/session";

import type { ZitadelSessionResult, ZitadelUserResult } from "./types.js";

/**
 * The event Qwik sets while a component renders. Qwik's hooks work only then: `useSignal()` and the
 * other `use*()` hooks refuse any other context.
 */
const RENDER_EVENT = "qRender";

/**
 * Whether the code runs inside a component, which is where the framework's hooks work. It reads the
 * invoke context instead of calling a hook: a hook called outside a component makes Qwik's
 * development build log an error and throw it again later, where the app cannot catch it.
 *
 * @returns `true` inside a component, `false` outside one.
 */
function insideComponent(): boolean {
  return _getContextEvent() === RENDER_EVENT;
}

/**
 * The store of each kind. A QRL can capture only serializable values, so a hook names its resource
 * by kind, and the browser-only task and `refresh` look the store up here.
 */
const STORES = {
  session: sessionStore,
  user: userStore,
} as const;

/**
 * What a bound resource returns, by kind: each snapshot field as a property of a Qwik store, and
 * `refresh` as a QRL.
 */
interface BoundResources {
  session: ZitadelSessionResult;
  user: ZitadelUserResult;
}

/**
 * The store of a kind, typed to that kind's snapshot.
 *
 * @param kind - Which resource's store to get.
 * @returns The store.
 */
function storeOf<K extends keyof BoundResources>(
  kind: K,
): BindableStore<Omit<BoundResources[K], "refresh">> {
  return STORES[kind]() as unknown as BindableStore<Omit<BoundResources[K], "refresh">>;
}

/**
 * Connects the store to the bound state, once per component and only in the browser, and registers
 * the cleanup that disconnects it. A component removed before its visible task runs stays released,
 * so the late task cannot connect a store nothing will disconnect.
 *
 * @param kind - Which resource's store to connect.
 * @param subscribed - The connected binding, if any.
 * @param released - Whether the component has been removed.
 * @param state - The Qwik store that receives each snapshot.
 * @param cleanup - Registers the function that runs when the task reruns or the component goes.
 */
function attachBinding<K extends keyof BoundResources>(
  kind: K,
  subscribed: Signal<NoSerialize<ResourceBinding<object>> | undefined>,
  released: Signal<boolean>,
  state: BoundResources[K],
  cleanup: (callback: () => void) => void,
): void {
  if (typeof window === "undefined" || released.value || subscribed.value) {
    return;
  }
  const binding = createResourceBinding(storeOf(kind));
  subscribed.value = noSerialize(binding);
  const update = (snapshot: object): void => {
    Object.assign(state, snapshot);
  };
  const disconnect = binding.connect(update);
  update(binding.snapshot());
  cleanup(() => {
    disconnect();
    subscribed.value = undefined;
    released.value = true;
  });
}

/**
 * Binds one kind of store to Qwik: its fields as a Qwik store, and `refresh` as a QRL.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param kind - Which resource to bind, such as `session`.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useBindResource<K extends keyof BoundResources>(
  hook: string,
  kind: K,
): BoundResources[K] {
  requireHookContext(hook, insideComponent());
  const initial = createResourceBinding(storeOf(kind)).initial;
  // The connected binding, kept out of serialization so only the browser holds it. A QRL cannot
  // capture the binding itself, so `refresh` and the browser-only task each build one from the kind.
  const subscribed = useSignal<NoSerialize<ResourceBinding<object>>>();
  const refresh = $(() => {
    const current = subscribed.value as ResourceBinding<object> | undefined;
    return (current ?? createResourceBinding(storeOf(kind))).refresh();
  }) as BoundResources[K]["refresh"];
  const state = useStore<BoundResources[K]>(
    { ...(initial as BoundResources[K]), refresh },
    { deep: false },
  );
  const released = useSignal(false);
  // The subscription starts in the browser only, so the server render stays `loading` and reads nothing.
  // The task connects during the first render, before the page can be removed. The visible task
  // connects a resumed page, where the first render ran on the server.
  useTask$(({ cleanup }) => {
    attachBinding(kind, subscribed, released, state, cleanup);
  });
  // biome-ignore lint/correctness/noQwikUseVisibleTask: a resumed page ran its first render on the server, where no task runs, so the visible task connects it.
  useVisibleTask$(
    ({ cleanup }) => {
      attachBinding(kind, subscribed, released, state, cleanup);
    },
    { strategy: "document-ready" },
  );
  return state;
}
