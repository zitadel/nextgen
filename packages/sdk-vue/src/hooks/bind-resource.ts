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
 * Vue's lifecycle starts the binding's connection once the component is mounted, or at once in an
 * effect scope outside a component, and stops it when the scope is disposed.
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
  const insideComponent = getCurrentInstance() !== null;
  const binding = createResourceBinding(store);
  const state = shallowReactive<S>({ ...binding.first(insideComponent) });
  const connection = binding.open((snapshot) => {
    Object.assign(state, snapshot);
  });
  if (insideComponent) {
    onMounted(connection.start);
  } else {
    connection.start();
  }
  onScopeDispose(connection.stop);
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
