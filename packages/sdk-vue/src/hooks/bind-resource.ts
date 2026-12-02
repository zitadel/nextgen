import {
  getCurrentInstance,
  getCurrentScope,
  onMounted,
  onScopeDispose,
  type Ref,
  shallowReactive,
  shallowReadonly,
  toRefs,
} from "vue";
import {
  type BindableStore,
  type ZitadelResourceOptions,
  requireHookContext,
} from "@zitadel/sdk-core/session";

/**
 * What a bound resource returns: each snapshot field as a read-only ref, and `refresh`.
 *
 * @typeParam S - The snapshot of the resource.
 */
type BoundResource<S> = {
  readonly [K in keyof S]: Readonly<Ref<S[K]>>;
} & {
  /**
   * Reads the resource again and resolves with the snapshot of the newest read.
   */
  refresh: () => Promise<S>;
};

/**
 * Binds one resource store to Vue, in the shape every hook of this SDK shares.
 *
 * Each hook is one call of it, so the hooks cannot drift apart. In order it runs the guard
 * (`requireHookContext`), looks the store up for the options as passed, builds the framework's
 * state from the store's initial snapshot, subscribes, takes `refresh` from the store, registers
 * the cleanup and returns the result. In a component it subscribes on mount, so the server render
 * and hydration show the initial snapshot; in a bare effect scope it subscribes at once. The refs
 * are read-only, so a component cannot change what the other components of the page see.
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
  requireHookContext(hook, getCurrentScope() !== undefined);
  const initial = lookup(options).getServerSnapshot();
  const state = shallowReactive<S>({ ...initial });
  let unsubscribe = (): void => {};
  /**
   * The store this scope subscribes to, found when it subscribes, so a store evicted while the
   * component waited to mount is replaced by the one the other components share.
   */
  let subscribed: BindableStore<S> | undefined;
  const subscribe = (): void => {
    const store = lookup(options);
    subscribed = store;
    const update = (): void => {
      Object.assign(state, store.getSnapshot());
    };
    unsubscribe = store.subscribe(update);
    update();
  };
  if (getCurrentInstance()) {
    onMounted(subscribe);
  } else {
    subscribe();
  }
  const refresh = (): Promise<S> => (subscribed ?? lookup(options)).refresh();
  onScopeDispose(() => {
    subscribed = undefined;
    unsubscribe();
  });
  return { ...toRefs(shallowReadonly(state)), refresh } as BoundResource<S>;
}
