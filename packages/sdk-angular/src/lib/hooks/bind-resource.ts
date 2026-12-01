import {
  afterNextRender,
  computed,
  DestroyRef,
  Injector,
  inject,
  type Signal,
  signal,
} from "@angular/core";
import { type ZitadelResourceOptions, requireHookContext } from "@zitadel/sdk-core/session";

/**
 * The part of a resource store that a hook binds to.
 *
 * @typeParam S - The snapshot of the resource.
 */
interface BindableStore<S> {
  /**
   * Returns the current snapshot.
   */
  getSnapshot: () => S;
  /**
   * Returns the snapshot to render on a server and to hydrate from.
   */
  getServerSnapshot: () => S;
  /**
   * Listens for snapshot changes and returns the function that stops listening.
   */
  subscribe: (listener: () => void) => () => void;
  /**
   * Reads the resource again and resolves with the snapshot of the newest read.
   */
  refresh: () => Promise<S>;
}

/**
 * What a bound resource returns: a read-only signal per snapshot field, and `refresh`.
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
 * the cleanup and returns the result. It must run in an injection context.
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
  const store = lookup(options);
  const initial = store.getServerSnapshot();
  const snapshot = signal(initial);
  let unsubscribe = (): void => {};
  afterNextRender(() => {
    const update = (): void => {
      snapshot.set(store.getSnapshot());
    };
    unsubscribe = store.subscribe(update);
    update();
  });
  const refresh = store.refresh;
  inject(DestroyRef).onDestroy(() => {
    unsubscribe();
  });
  const fields = Object.fromEntries(
    (Object.keys(initial) as (keyof S)[]).map((key) => [key, computed(() => snapshot()[key])]),
  );
  return { ...fields, refresh } as BoundResource<S>;
}
