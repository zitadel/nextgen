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
  type ZitadelResourceConnection,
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
 * Starts the component's connection, once per component and only in the browser, and registers the
 * cleanup that stops it. The connection is kept after it stops, so a task that runs after the
 * component is gone finds it stopped and connects nothing.
 *
 * @param kind - Which resource's store to connect.
 * @param connection - The component's connection, if one was opened.
 * @param state - The Qwik store that receives each snapshot.
 * @param cleanup - Registers the function that runs when the component goes.
 */
function attachConnection<K extends ZitadelResourceKind>(
  kind: K,
  connection: Signal<NoSerialize<ZitadelResourceConnection> | undefined>,
  state: ZitadelResourceResult<ZitadelResourceSnapshots[K]>,
  cleanup: (callback: () => void) => void,
): void {
  if (typeof window === "undefined") {
    return;
  }
  if (!connection.value) {
    const binding = createResourceBinding(resourceStore(kind));
    connection.value = noSerialize(
      binding.open((snapshot) => {
        Object.assign(state, snapshot);
      }),
    );
  }
  const current = connection.value;
  current?.start();
  cleanup(() => {
    current?.stop();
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
 * @param hook - The hook's name, for the guard's message.
 * @param kind - Which resource to bind, such as `session`.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 */
export function useBindResource<K extends ZitadelResourceKind>(
  hook: string,
  kind: K,
): ZitadelResourceResult<ZitadelResourceSnapshots[K]> {
  requireHookContext(hook, insideComponent());
  const binding = createResourceBinding(resourceStore(kind));
  // The connection, kept out of serialization so only the browser holds it.
  const connection = useSignal<NoSerialize<ZitadelResourceConnection>>();
  const refresh = $(() => {
    return createResourceBinding(resourceStore(kind)).refresh();
  });
  const state = useStore<ZitadelResourceResult<ZitadelResourceSnapshots[K]>>(
    { ...binding.result(binding.first(true)), refresh },
    { deep: false },
  );
  // The subscription starts in the browser only, so the server render stays `loading` and reads nothing.
  // The task connects during the first render, before the page can be removed. The visible task
  // connects a resumed page, where the first render ran on the server.
  useTask$(({ cleanup }) => {
    attachConnection(kind, connection, state, cleanup);
  });
  // biome-ignore lint/correctness/noQwikUseVisibleTask: a resumed page ran its first render on the server, where no task runs, so the visible task connects it.
  useVisibleTask$(
    ({ cleanup }) => {
      attachConnection(kind, connection, state, cleanup);
    },
    { strategy: "document-ready" },
  );
  return state;
}
