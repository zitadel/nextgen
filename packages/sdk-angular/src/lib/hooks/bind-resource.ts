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
  createResourceBinding,
  requireHookContext,
  type ZitadelResourceOptions,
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
  const binding = createResourceBinding(lookup, options);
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
