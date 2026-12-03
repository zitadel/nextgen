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
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
} from "@zitadel/sdk-core/session";

type BoundResource<S> = {
  readonly [K in keyof S]: Readonly<Ref<S[K]>>;
} & {
  refresh: () => Promise<S>;
};

/**
 * Binds one store to Vue: each field as a ref, and `refresh`.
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
  const binding = createResourceBinding(store);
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
