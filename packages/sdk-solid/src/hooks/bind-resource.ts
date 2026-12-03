import { getOwner, onCleanup, onMount } from "solid-js";
import { createStore, reconcile } from "solid-js/store";
import {
  type ZitadelBindableStore,
  createResourceBinding,
  requireHookContext,
  type ZitadelResourceResult,
} from "@zitadel/sdk-core/session";

/**
 * Binds one store to Solid: its fields as reactive getters, and `refresh`.
 *
 * Solid's lifecycle starts the binding's connection once the component is mounted, so a hydrating
 * render matches the server's markup, and stops it when the owner is cleaned up. An owner cleaned up
 * before it mounts leaves the connection stopped, so the late mount connects nothing.
 *
 * @param hook - The hook's name, for the guard's message.
 * @param store - The store to bind, such as `sessionStore()`.
 * @returns The snapshot's fields and `refresh`.
 */
export function bindResource<S extends object>(
  hook: string,
  store: ZitadelBindableStore<S>,
): ZitadelResourceResult<S> {
  const insideComponent = getOwner() !== null;
  requireHookContext(hook, insideComponent);
  const binding = createResourceBinding(store);
  const [state, setState] = createStore<S>({ ...binding.first(insideComponent) });
  const connection = binding.open((snapshot) => {
    setState(reconcile<S, S>({ ...snapshot }));
  });
  onMount(connection.start);
  onCleanup(connection.stop);
  const result = { refresh: binding.refresh } as ZitadelResourceResult<S>;
  for (const key of binding.fields) {
    Object.defineProperty(result, key, {
      enumerable: true,
      get: () => state[key],
    });
  }
  return result;
}
