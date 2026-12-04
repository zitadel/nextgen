import {
  getCurrentInstance,
  getCurrentScope,
  onMounted,
  onScopeDispose,
  type Ref,
  shallowReactive,
  shallowReadonly,
  toRef,
} from "vue";
import {
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
  type ZitadelHookLifecycle,
  type ZitadelResourceRefresh,
} from "@zitadel/sdk-core/session";

/**
 * What the Vue binding returns: each snapshot field as a read-only ref, and `refresh`.
 */
type BoundResource<S> = {
  readonly [K in keyof S]: Readonly<Ref<S[K]>>;
} & ZitadelResourceRefresh<S>;

/**
 * Binds one store to Vue: each field as a ref, and `refresh`.
 *
 * Vue's lifecycle connects the binding once the component is mounted, or at once when the component
 * has already mounted or there is no component, and disconnects it when the scope is disposed.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns The snapshot's fields as refs, and `refresh`.
 */
export function bindResource<S extends object>(
  hook: string,
  store: ZitadelBindableStore<S>,
): BoundResource<S> {
  requireHookContext(hook, getCurrentScope() !== undefined);
  const instance = getCurrentInstance();
  const lifecycle: ZitadelHookLifecycle = {
    mounted: instance === null || instance.isMounted,
    afterMount: (start) => {
      onMounted(start);
    },
    onDispose: (stop) => {
      onScopeDispose(stop);
    },
  };
  const binding = createResourceBinding(store);
  const state = shallowReactive<S>({ ...binding.first(lifecycle) });
  binding.attach(lifecycle, (snapshot) => {
    Object.assign(state, snapshot);
  });
  const fields = shallowReadonly(state);
  const result = { refresh: binding.refresh } as BoundResource<S>;
  for (const key of binding.fields) {
    Object.defineProperty(result, key, {
      enumerable: true,
      value: toRef(fields, key),
    });
  }
  return result;
}
