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
  createResourceBinding,
  requireHookContext,
  resourceStore,
  type ZitadelBindableStore,
  type ZitadelHookLifecycle,
  type ZitadelResourceKind,
  type ZitadelResourceResult,
  type ZitadelResourceSnapshots,
} from "@zitadel/sdk-core/session";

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
 * What a hook binds: a resource kind, which sdk-core's table resolves to its store, or a store.
 */
type BindTarget<S extends object> = string | NoSerialize<ZitadelBindableStore<S>>;

/**
 * Resolves a bind target to its store.
 *
 * @param target - A resource kind, or a store.
 * @returns The store, which is the target itself when a store was given.
 */
function resolveStore<S extends object>(target: BindTarget<S>): ZitadelBindableStore<S> {
  if (typeof target === "string") {
    return resourceStore(target as ZitadelResourceKind) as unknown as ZitadelBindableStore<S>;
  }
  if (!target) {
    throw new Error("The store is gone: a resumed page cannot restore a store passed to a hook.");
  }
  return target;
}

/**
 * Connects the component's binding, once per component and only in the browser, and registers the
 * cleanup that disconnects it. A Qwik task runs once the component is mounted, so the binding
 * connects at once. The disconnect is kept after it runs, so a task that runs after the component is
 * gone finds the binding attached and connects nothing.
 *
 * @param target - Which resource's store to connect.
 * @param detach - The component's disconnect, once the binding is attached.
 * @param state - The Qwik store that receives each snapshot.
 * @param cleanup - Registers the function that runs when the component goes.
 */
function attachConnection<S extends object>(
  target: BindTarget<S>,
  detach: Signal<NoSerialize<() => void> | undefined>,
  state: ZitadelResourceResult<S>,
  cleanup: (callback: () => void) => void,
): void {
  if (typeof window === "undefined") {
    return;
  }
  if (!detach.value) {
    const stops: (() => void)[] = [];
    const lifecycle: ZitadelHookLifecycle = {
      mounted: true,
      afterMount: (start) => {
        start();
      },
      onDispose: (stop) => {
        stops.push(stop);
      },
    };
    createResourceBinding(resolveStore(target)).attach(lifecycle, (snapshot) => {
      Object.assign(state, snapshot);
    });
    detach.value = noSerialize(() => {
      for (const stop of stops) {
        stop();
      }
    });
  }
  const current = detach.value;
  cleanup(() => {
    current?.();
  });
}

/**
 * Binds one resource to Qwik: its fields as a Qwik store, and `refresh` as a QRL.
 *
 * A QRL can capture only serializable values, so the hook names its resource by kind, and the
 * browser-only tasks and `refresh` look the store up in sdk-core's table. Qwik's tasks are the
 * framework's lifecycle: they start the binding's connection in the browser and stop it when the
 * component goes.
 *
 * A store passed in place of a kind cannot be serialized, so it is kept with `noSerialize`: it
 * serves the page that created it, and a resumed page that never ran the hook has no store to
 * connect.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param kind - Which resource to bind, such as `session`, or the store to bind.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useBindResource<K extends ZitadelResourceKind>(
  hook: string,
  kind: K,
): ZitadelResourceResult<ZitadelResourceSnapshots[K]>;
export function useBindResource<S extends object>(
  hook: string,
  store: ZitadelBindableStore<S>,
): ZitadelResourceResult<S>;
export function useBindResource(
  hook: string,
  source: string | ZitadelBindableStore<object>,
): ZitadelResourceResult<object> {
  requireHookContext(hook, insideComponent());
  const kind: BindTarget<object> = typeof source === "string" ? source : noSerialize(source);
  const binding = createResourceBinding(resolveStore(kind));
  // The binding's disconnect, kept out of serialization so only the browser holds it.
  const detach = useSignal<NoSerialize<() => void>>();
  const refresh = $(() => {
    return createResourceBinding(resolveStore(kind)).refresh();
  });
  const state = useStore<ZitadelResourceResult<object>>(
    { ...binding.result(binding.first({ mounted: false })), refresh },
    { deep: false },
  );
  // The subscription starts in the browser only, so the server render stays `loading` and reads nothing.
  // The task connects during the first render, before the page can be removed. The visible task
  // connects a resumed page, where the first render ran on the server.
  useTask$(({ cleanup }) => {
    attachConnection(kind, detach, state, cleanup);
  });
  // biome-ignore lint/correctness/noQwikUseVisibleTask: a resumed page ran its first render on the server, where no task runs, so the visible task connects it.
  useVisibleTask$(
    ({ cleanup }) => {
      attachConnection(kind, detach, state, cleanup);
    },
    { strategy: "document-ready" },
  );
  return state;
}
