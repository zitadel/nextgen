import { getContext } from "svelte";
import { derived, type Readable, readable } from "svelte/store";
import {
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
  type ZitadelHookLifecycle,
  type ZitadelResourceRefresh,
  type ZitadelResourceResult,
} from "@zitadel/sdk-core/session";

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
 * The readable's start and stop are the framework's lifecycle: the first subscriber connects the
 * binding and the last one disconnects it. Inside a component the first value is the loading
 * snapshot, the one the server rendered, and the binding connects a microtask later, so hydration
 * matches the server's markup. Outside a component nothing hydrates, so a subscriber, and a one-shot
 * `get()`, receives the store's current answer at once.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns A readable of the snapshot and `refresh`.
 */
export function bindResource<S extends object>(
  hook: string,
  store: ZitadelBindableStore<S>,
): Readable<ZitadelResourceResult<S>> & ZitadelResourceRefresh<S> {
  requireHookContext(hook);
  const mounted = !insideComponent();
  const binding = createResourceBinding(store);
  const state = readable<S>(binding.first({ mounted }), (set) => {
    const stops: (() => void)[] = [];
    const lifecycle: ZitadelHookLifecycle = {
      mounted,
      afterMount: (start) => {
        queueMicrotask(start);
      },
      onDispose: (stop) => {
        stops.push(stop);
      },
    };
    binding.attach(lifecycle, set);
    return () => {
      for (const stop of stops) {
        stop();
      }
    };
  });
  const { subscribe } = derived<Readable<S>, ZitadelResourceResult<S>>(
    state,
    (snapshot) => {
      return binding.result(snapshot);
    },
    binding.result(binding.first({ mounted })),
  );
  return { subscribe, refresh: binding.refresh };
}
