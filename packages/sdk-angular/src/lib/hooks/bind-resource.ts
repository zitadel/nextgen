import {
  afterNextRender,
  computed,
  DestroyRef,
  Injector,
  inject,
  type Signal,
  signal,
} from "@angular/core";
import {
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
  type ZitadelHookLifecycle,
  type ZitadelResourceRefresh,
} from "@zitadel/sdk-core/session";

/**
 * What the Angular binding returns: each snapshot field as a signal, and `refresh`.
 */
type BoundResource<S> = {
  readonly [K in keyof S]: Signal<S[K]>;
} & ZitadelResourceRefresh<S>;

/**
 * Whether the code runs inside an injection context, where the framework's hooks work.
 *
 * @returns `true` inside an injection context, `false` outside one.
 */
function inInjectionContext(): boolean {
  try {
    inject(Injector);
    return true;
  } catch {
    return false;
  }
}

/**
 * Binds one store to Angular: each field as a signal, and `refresh`.
 *
 * Angular's lifecycle connects the binding after the next render, so a hydrating render matches the
 * server's markup, and disconnects it when the injection context is destroyed. Angular renders again
 * after a late call too, so the binding always waits for that render.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns The snapshot's fields as signals, and `refresh`.
 */
export function bindResource<S extends object>(
  hook: string,
  store: ZitadelBindableStore<S>,
): BoundResource<S> {
  requireHookContext(hook, inInjectionContext());
  const destroyRef = inject(DestroyRef);
  const lifecycle: ZitadelHookLifecycle = {
    mounted: false,
    afterMount: (start) => {
      afterNextRender(start);
    },
    onDispose: (stop) => {
      destroyRef.onDestroy(stop);
    },
  };
  const binding = createResourceBinding(store);
  const state = signal<S>(binding.first(lifecycle));
  binding.attach(lifecycle, (snapshot) => {
    state.set(snapshot);
  });
  const result = { refresh: binding.refresh } as BoundResource<S>;
  for (const key of binding.fields) {
    Object.defineProperty(result, key, {
      enumerable: true,
      value: computed(() => state()[key]),
    });
  }
  return result;
}
