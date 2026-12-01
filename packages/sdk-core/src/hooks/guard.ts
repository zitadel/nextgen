import { ZitadelRuntimeError } from "../runtime-error.js";

/**
 * Throws when a hook is called where its framework cannot clean up after it.
 *
 * Every UI SDK calls this first in each hook, with the same shape, so the hooks read the same in
 * every framework. A framework with a place to clean up passes whether the call is inside it. A
 * framework that has no such place, or that already throws on its own, leaves `inside` at its default
 * `true`, which is deliberate for React, Svelte, Qwik and Angular. Svelte's stores work anywhere.
 *
 * @param hook - The hook's name, for the message.
 * @param inside - Whether the call is inside the framework's cleanup place. Defaults to `true`.
 * @throws {ZitadelRuntimeError} With the code `E_ZITADEL_HOOK_OUTSIDE_COMPONENT` when `inside` is false.
 * @internal
 */
export function requireHookContext(hook: string, inside = true): void {
  if (!inside) {
    throw new ZitadelRuntimeError(
      "E_ZITADEL_HOOK_OUTSIDE_COMPONENT",
      `${hook}() must be called in a component's setup or in an effect scope, so that its subscription can be removed.`,
    );
  }
}
