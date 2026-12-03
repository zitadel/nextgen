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
} from "@zitadel/sdk-core/session";

type BoundResource<S> = {
  readonly [K in keyof S]: Signal<S[K]>;
} & {
  refresh: () => Promise<S>;
};

/**
 * Whether the code runs inside an injection context, where the framework's hooks work.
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
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns The snapshot's fields as signals, and `refresh`.
 */
export function bindResource<S extends object>(
  hook: string,
  store: ZitadelBindableStore<S>,
): BoundResource<S> {
  requireHookContext(hook, inInjectionContext());
  const binding = createResourceBinding(store);
  const state = signal<S>({ ...binding.initial });
  const link: { disconnect?: () => void; destroyed: boolean } = { destroyed: false };
  afterNextRender(() => {
    if (link.destroyed) {
      return;
    }
    link.disconnect = binding.connect((snapshot) => {
      state.set(snapshot);
    });
    state.set(binding.snapshot());
  });
  inject(DestroyRef).onDestroy(() => {
    link.destroyed = true;
    link.disconnect?.();
  });
  const result = { refresh: binding.refresh } as BoundResource<S>;
  for (const key of Object.keys(binding.initial) as (keyof S)[]) {
    Object.defineProperty(result, key, {
      enumerable: true,
      value: computed(() => state()[key]),
    });
  }
  return result;
}
