import { getContext } from "svelte";
import { derived, type Readable, readable } from "svelte/store";
import {
  type BindableStore,
  createResourceBinding,
  requireHookContext,
} from "@zitadel/sdk-core/session";

type BoundResource<S> = S & {
  refresh: () => Promise<S>;
};

/**
 * Whether the code runs while a component initialises, where hydration needs the server's first value.
 *
 * @remarks
 * Svelte has no public way to ask, so the probe calls `getContext`, which throws outside a component
 * without logging anything.
 *
 * @returns `true` inside a component's initialisation, `false` anywhere else.
 */
function insideComponent(): boolean {
  try {
    getContext(Symbol.for("@zitadel/sdk-svelte:probe"));
    return true;
  } catch {
    return false;
  }
}

/**
 * Binds one store to Svelte: a readable of the snapshot, with `refresh` on each value.
 *
 * @remarks
 * Inside a component the first value is the loading snapshot, the one the server rendered, and the
 * store's answer follows a microtask later, so hydration matches the server's markup. Outside a
 * component nothing hydrates, so a subscriber, and a one-shot `get()`, receives the store's current
 * answer at once.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns A readable of the snapshot and `refresh`.
 */
export function bindResource<S extends object>(
  hook: string,
  store: BindableStore<S>,
): Readable<BoundResource<S>> & { refresh: () => Promise<S> } {
  requireHookContext(hook);
  const hydrating = insideComponent();
  const binding = createResourceBinding(store);
  const state = readable<S>(binding.initial, (set) => {
    const link = { active: true };
    const disconnect = binding.connect(set);
    if (!hydrating) {
      set(binding.snapshot());
    } else {
      queueMicrotask(() => {
        if (link.active) {
          set(binding.snapshot());
        }
      });
    }
    return () => {
      link.active = false;
      disconnect();
    };
  });
  const { subscribe } = derived<Readable<S>, BoundResource<S>>(
    state,
    (snapshot) => ({ ...snapshot, refresh: binding.refresh }),
    { ...binding.initial, refresh: binding.refresh },
  );
  return { subscribe, refresh: binding.refresh };
}
