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
  createResourceBinding,
  requireHookContext,
  type ZitadelResourceOptions,
} from "@zitadel/sdk-core/session";

type BoundResource<S> = {
  readonly [K in keyof S]: Readonly<Ref<S[K]>>;
} & {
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
  const binding = createResourceBinding(lookup, options);
  const state = shallowReactive<S>({ ...binding.initial });
  const link: { disconnect?: () => void } = {};
  const update = (snapshot: S): void => {
    Object.assign(state, snapshot);
  };
  const connect = (): void => {
    link.disconnect = binding.connect(update);
    update(binding.snapshot());
  };
  if (getCurrentInstance()) {
    onMounted(connect);
  } else {
    connect();
  }
  onScopeDispose(() => {
    link.disconnect?.();
  });
  return { ...toRefs(shallowReadonly(state)), refresh: binding.refresh } as BoundResource<S>;
}
