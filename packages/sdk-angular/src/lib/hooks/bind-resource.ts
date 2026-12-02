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
  type BindableStore,
  type ZitadelResourceOptions,
  requireHookContext,
} from "@zitadel/sdk-core/session";

/**
 * What a bound resource returns: each snapshot field as a read-only signal, and `refresh`.
 *
 * @typeParam S - The snapshot of the resource.
 */
type BoundResource<S> = {
  readonly [K in keyof S]: Signal<S[K]>;
} & {
  /**
   * Reads the resource again and resolves with the snapshot of the newest read.
   */
  refresh: () => Promise<S>;
};

/**
 * Tells whether the caller runs in an Angular injection context.
 *
 * Angular has no public check that answers without throwing: `assertInInjectionContext` and
 * `inject` both throw `NG0203` outside one. Catching that error lets the hook report the SDK's
 * own code instead, the same code the other UI SDKs throw.
 *
 * @returns `true` when `inject` can run here, `false` otherwise.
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
 * Binds one resource store to Angular, in the shape every hook of this SDK shares.
 *
 * Each hook is one call of it, so the hooks cannot drift apart. In order it runs the guard
 * (`requireHookContext`), looks the store up for the options as passed, builds the framework's
 * state from the store's initial snapshot, subscribes, takes `refresh` from the store, registers
 * the cleanup and returns the result. It subscribes after the next render, so the server render
 * and hydration show the initial snapshot, and not at all when the owner is destroyed before that
 * render. It must run in an injection context.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param lookup - Returns the store for the options, such as `sessionStore`.
 * @param options - Which project and proxy path to read; they fall back to `configureZitadel`.
 * @returns The snapshot's fields and `refresh`, in the form the framework reads.
 * @throws {ZitadelRuntimeError} With the code `E_ZITADEL_HOOK_OUTSIDE_COMPONENT` when the hook
 *   runs where the framework cannot clean up after it.
 */
export function bindResource<S extends object>(
  hook: string,
  lookup: (options: ZitadelResourceOptions) => BindableStore<S>,
  options: ZitadelResourceOptions,
): BoundResource<S> {
  requireHookContext(hook, inInjectionContext());
  const initial = lookup(options).getServerSnapshot();
  const state = signal<S>({ ...initial });
  let destroyed = false;
  let unsubscribe = (): void => {};
  /**
   * The store this injector subscribes to, found after the first render, so a store evicted before
   * that render is replaced by the one the other components share.
   */
  let subscribed: BindableStore<S> | undefined;
  afterNextRender(() => {
    if (destroyed) {
      return;
    }
    const store = lookup(options);
    subscribed = store;
    const update = (): void => {
      state.set(store.getSnapshot());
    };
    unsubscribe = store.subscribe(update);
    update();
  });
  const refresh = (): Promise<S> => (subscribed ?? lookup(options)).refresh();
  inject(DestroyRef).onDestroy(() => {
    destroyed = true;
    subscribed = undefined;
    unsubscribe();
  });
  const result = { refresh } as BoundResource<S>;
  for (const key of Object.keys(initial) as (keyof S)[]) {
    Object.defineProperty(result, key, {
      enumerable: true,
      value: computed(() => state()[key]),
    });
  }
  return result;
}
