import {
  afterNextRender,
  DestroyRef,
  EnvironmentInjector,
  Injector,
  inject,
  signal,
} from "@angular/core";
import {
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
  resourceStore,
  type ZitadelResourceKind,
  type ZitadelResourceOptions,
  type ZitadelResourceSnapshots,
  type ZitadelHookLifecycle,
} from "@zitadel/sdk-core/session";

import { ZITADEL_SESSION_STORE } from "../session-store.token.js";
import { USER_STORE } from "../user-store.token.js";
import { type BoundResource, boundResource, SharedResources } from "./shared-resources.js";

/**
 * The resources whose store comes from the injector. Every other resource has the page's store.
 */
const INJECTED_STORES: {
  [K in ZitadelResourceKind]?: () => ZitadelBindableStore<ZitadelResourceSnapshots[K]>;
} = {
  session: () => {
    return inject(ZITADEL_SESSION_STORE);
  },
  user: () => {
    return inject(USER_STORE);
  },
};

/**
 * Whether the code runs inside an injection context, where the framework's hooks work.
 *
 * @returns `true` inside an injection context, `false` outside one.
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
 * Angular's lifecycle connects the binding after the next render, so a hydrating render matches the
 * server's markup, and disconnects it when the injection context is destroyed. Angular renders again
 * after a late call too, so the binding always waits for that render.
 *
 * An environment injection context, such as a route guard, a resolver or a root service, lives as
 * long as the application or longer than the call. Every call there gets the application's one
 * binding of the store, so no call leaves a subscription behind.
 *
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns The snapshot's fields as signals, and `refresh`.
 */
function bindStore<S extends object>(store: ZitadelBindableStore<S>): BoundResource<S> {
  if (inject(Injector) instanceof EnvironmentInjector) {
    return inject(SharedResources).bind(store);
  }
  const destroyRef = inject(DestroyRef);
  const lifecycle: ZitadelHookLifecycle = {
    mounted: false,
    afterMount: (start) => {
      afterNextRender(start);
    },
    onDispose: (stop) => {
      destroyRef.onDestroy(stop);
    },
  };
  const binding = createResourceBinding(store);
  const state = signal<S>(binding.first(lifecycle));
  binding.attach(lifecycle, (snapshot) => {
    state.set(snapshot);
  });
  return boundResource(state, binding.fields, binding.refresh);
}

/**
 * Binds a resource, named by kind, to the framework's reactivity. Every hook of this SDK is one call
 * of it, so a new resource needs no binding code of its own.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param kind - Which resource to bind, such as `session` or `myProfile`.
 * @param options - The options of the read, for a resource that takes them.
 * @returns The resource's fields and `refresh`, in the form this framework reads.
 */
export function bindResource<K extends ZitadelResourceKind>(
  hook: string,
  kind: K,
  options?: ZitadelResourceOptions[K],
): BoundResource<ZitadelResourceSnapshots[K]> {
  requireHookContext(hook, inInjectionContext());
  const injected = INJECTED_STORES[kind];
  return bindStore(injected ? injected() : resourceStore(kind, options));
}
