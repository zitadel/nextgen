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
  type ZitadelHookLifecycle,
  type ZitadelResourceKind,
  type ZitadelResourceOptions,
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
 * Connects the component's binding, once per component and only in the browser, and registers the
 * cleanup that disconnects it. A Qwik task runs once the component is mounted, so the binding
 * connects at once. The disconnect is kept after it runs, so a task that runs after the component is
 * gone finds the binding attached and connects nothing.
 *
 * @param kind - Which resource's store to connect.
 * @param options - The options of the read, for a resource that takes them.
 * @param detach - The component's disconnect, once the binding is attached.
 * @param state - The Qwik store that receives each snapshot.
 * @param cleanup - Registers the function that runs when the component goes.
 */
function attachConnection<K extends ZitadelResourceKind>(
  kind: K,
  options: ZitadelResourceOptions[K] | undefined,
  detach: Signal<NoSerialize<() => void> | undefined>,
  state: ZitadelResourceResult<ZitadelResourceSnapshots[K]>,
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
    createResourceBinding(resourceStore(kind, options)).attach(lifecycle, (snapshot) => {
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
 * Binds a resource, named by kind, to the framework's reactivity. Every hook of this SDK is one call
 * of it, so a new resource needs no binding code of its own.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param kind - Which resource to bind, such as `session` or `myProfile`.
 * @param options - The options of the read, for a resource that takes them.
 * @returns The resource's fields and `refresh`, in the form this framework reads.
 */
export function useBindResource<K extends ZitadelResourceKind>(
  hook: string,
  kind: K,
  options?: ZitadelResourceOptions[K],
): ZitadelResourceResult<ZitadelResourceSnapshots[K]> {
  // A QRL can capture only serializable values, so the hook names its resource by kind and passes
  // its options as plain data; the browser-only tasks and `refresh` look the store up in sdk-core's
  // table, so a resumed page reads the same store. Qwik's tasks are the framework's lifecycle: they
  // start the binding's connection in the browser and stop it when the component goes.
  requireHookContext(hook, insideComponent());
  const binding = createResourceBinding(resourceStore(kind, options));
  // The binding's disconnect, kept out of serialization so only the browser holds it.
  const detach = useSignal<NoSerialize<() => void>>();
  const refresh = $(() => {
    return createResourceBinding(resourceStore(kind, options)).refresh();
  });
  const state = useStore<ZitadelResourceResult<ZitadelResourceSnapshots[K]>>(
    { ...binding.result(binding.first({ mounted: false })), refresh },
    { deep: false },
  );
  // The subscription starts in the browser only, so the server render stays `loading` and reads nothing.
  // The task connects during the first render, before the page can be removed. The visible task
  // connects a resumed page, where the first render ran on the server.
  useTask$(({ cleanup }) => {
    attachConnection(kind, options, detach, state, cleanup);
  });
  // biome-ignore lint/correctness/noQwikUseVisibleTask: a resumed page ran its first render on the server, where no task runs, so the visible task connects it.
  useVisibleTask$(
    ({ cleanup }) => {
      attachConnection(kind, options, detach, state, cleanup);
    },
    { strategy: "document-ready" },
  );
  return state;
}
