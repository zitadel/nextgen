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
  type ZitadelActionsOf,
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
  resourceStore,
  type ZitadelResourceKind,
  type ZitadelResourceOptions,
  type ZitadelResourceSnapshots,
  type ZitadelHookLifecycle,
  type ZitadelResourceRefresh,
} from "@zitadel/sdk-core/session";

/**
 * What the Vue binding returns: each snapshot field as a read-only ref, `refresh`, and the actions
 * of the resource beside them, or none for a resource without actions.
 *
 * @typeParam S - The snapshot of the resource.
 * @typeParam A - The actions of the resource.
 */
type BoundResource<S, A extends object = object> = {
  readonly [K in keyof S]: Readonly<Ref<S[K]>>;
} & ZitadelResourceRefresh<S> &
  A;

/**
 * Binds one store to Vue: each field as a ref, `refresh`, and the store's actions.
 *
 * Vue's lifecycle connects the binding once the component is mounted, or at once when the component
 * has already mounted or there is no component, and disconnects it when the scope is disposed.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns The snapshot's fields as refs, `refresh`, and the actions of the store.
 */
function bindStore<S extends object, A extends object>(
  hook: string,
  store: ZitadelBindableStore<S, A>,
): BoundResource<S, A> {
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
  const result = { refresh: binding.refresh, ...binding.actions } as BoundResource<S, A>;
  for (const key of binding.fields) {
    Object.defineProperty(result, key, {
      enumerable: true,
      value: toRef(fields, key),
    });
  }
  return result;
}

/**
 * Binds a resource, named by kind, to the framework's reactivity. Every hook of this SDK is one call
 * of it, so a new resource needs no binding code of its own.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param kind - Which resource to bind, such as `session` or `myProfile`.
 * @param options - The options of the read, for a resource that takes them.
 * @returns The resource's fields, `refresh` and its actions, in the form this framework reads.
 */
export function bindResource<K extends ZitadelResourceKind>(
  hook: string,
  kind: K,
  options?: ZitadelResourceOptions[K],
): BoundResource<ZitadelResourceSnapshots[K], ZitadelActionsOf<K>> {
  return bindStore(hook, resourceStore(kind, options));
}
