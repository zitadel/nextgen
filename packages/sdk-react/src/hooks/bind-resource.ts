import * as React from "react";
import { useCallback, useId, useMemo, useSyncExternalStore } from "react";
import {
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
  resourceStore,
  type ZitadelResourceKind,
  type ZitadelResourceOptions,
  type ZitadelResourceSnapshots,
  type ZitadelHookLifecycle,
  type ZitadelActionsOf,
  type ZitadelResourceResult,
} from "@zitadel/sdk-core/session";

/**
 * The part of React's internals that holds the hooks dispatcher: `H` from React 19 on,
 * `ReactCurrentDispatcher` before.
 */
interface ReactInternals {
  /**
   * The hooks dispatcher of React 19 and later: `null` while no component renders, and set during a
   * render.
   */
  H?: unknown;
  /**
   * The holder of the hooks dispatcher in React 18 and earlier.
   */
  ReactCurrentDispatcher?: {
    /**
     * The hooks dispatcher: `null` while no component renders, and set during a render.
     */
    current: unknown;
  };
}

/**
 * Reads React's current hooks dispatcher without calling a hook.
 *
 * @returns The dispatcher, `null` when no component renders, or `undefined` when this React keeps
 * it somewhere else.
 */
function currentDispatcher(): unknown {
  const internals = React as unknown as Record<string, ReactInternals | undefined>;
  const modern = internals.__CLIENT_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE;
  if (modern && "H" in modern) {
    return modern.H;
  }
  const legacy = internals.__SECRET_INTERNALS_DO_NOT_USE_OR_YOU_WILL_BE_FIRED;
  if (legacy?.ReactCurrentDispatcher) {
    return legacy.ReactCurrentDispatcher.current;
  }
  return undefined;
}

/**
 * Whether the code runs inside a component, which is where the framework's hooks work.
 *
 * @remarks
 * React has no public way to ask. Calling a hook outside a component makes React log its own
 * "Invalid hook call" error, so the probe first reads React's dispatcher: none means no component
 * renders, and the probe answers without calling a hook. With a dispatcher, or on a React that keeps
 * it elsewhere, the probe calls `useId()`, which throws without logging where hooks are not allowed.
 *
 * @returns `true` inside a component's render, `false` anywhere else.
 */
function insideComponent(): boolean {
  if (currentDispatcher() === null) {
    return false;
  }
  try {
    // biome-ignore lint/correctness/useHookAtTopLevel: the probe runs on every render, so the hook order never changes; it only detects a missing component.
    useId();
    return true;
  } catch {
    return false;
  }
}

/**
 * Binds one store to React: its snapshot, `refresh` and the store's actions.
 *
 * React's `useSyncExternalStore` is the framework's lifecycle here: it subscribes once the component
 * has mounted, so the binding connects at once, and it unsubscribes when the component goes. It
 * shows the binding's first value while it hydrates.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns The snapshot's fields, `refresh` and the actions, if the store has any.
 */
function useBindStore<S extends object, A extends object>(
  hook: string,
  store: ZitadelBindableStore<S, A>,
): ZitadelResourceResult<S, A> {
  requireHookContext(hook, insideComponent());
  const binding = useMemo(() => createResourceBinding(store), [store]);
  const subscribe = useCallback(
    (notify: () => void) => {
      const stops: (() => void)[] = [];
      const lifecycle: ZitadelHookLifecycle = {
        mounted: true,
        afterMount: (start) => {
          start();
        },
        onDispose: (stop) => {
          stops.push(stop);
        },
      };
      binding.attach(lifecycle, () => {
        notify();
      });
      return () => {
        for (const stop of stops) {
          stop();
        }
      };
    },
    [binding],
  );
  const serverSnapshot = useCallback(() => {
    return binding.first({ mounted: false });
  }, [binding]);
  const state = useSyncExternalStore(subscribe, binding.snapshot, serverSnapshot);
  return useMemo(() => binding.result(state), [state, binding]);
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
export function useBindResource<K extends ZitadelResourceKind>(
  hook: string,
  kind: K,
  options?: ZitadelResourceOptions[K],
): ZitadelResourceResult<ZitadelResourceSnapshots[K], ZitadelActionsOf<K>> {
  return useBindStore(hook, resourceStore(kind, options));
}
