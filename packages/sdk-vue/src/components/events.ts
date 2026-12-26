/**
 * Resolves the callback for one widget event, so a `.once` template listener keeps working.
 *
 * Vue compiles `@login-complete="h"` to the `onLoginComplete` prop, which the component declares, but
 * it compiles `@login-complete.once="h"` to `onLoginCompleteOnce` alone. That key is not a declared
 * prop, so it arrives in `attrs` and nothing would ever read it: with an `emits` option Vue's own
 * `emit` resolved the suffix, and these components call the callback directly instead, to forward
 * what it returns to the detail's `waitUntil`. The returned lookup therefore falls back to the
 * `Once` key and fires it at most once per event name, beside the declared prop when both are
 * bound, which is how Vue's own `emit` treats them
 * (`instance.emitted[handlerName]`): a template listener is often a fresh arrow on every render,
 * so keying on the function would fire it again after any re-render.
 *
 * @param attrs - The component's `attrs`, which carry the undeclared `on<Event>Once` keys.
 * @returns A lookup that takes an event's callback name and the declared prop, and answers with the
 *   callback to run, or `undefined` when the app bound none.
 *
 * @example
 * ```ts
 * import { withDetail } from "@zitadel/sdk-core/types";
 *
 * const handlerFor = widgetHandlers(attrs);
 * h(widgetTags.logout, {
 *   onZitadelSignout: (event: Event) => withDetail(event, handlerFor("onSignout", props.onSignout)),
 * });
 * ```
 */
export function widgetHandlers(
  attrs: Record<string, unknown>,
): <Detail>(
  name: string,
  declared: ((detail: Detail) => unknown) | undefined,
) => ((detail: Detail) => unknown) | undefined {
  const fired = new Set<string>();
  return <Detail>(name: string, declared: ((detail: Detail) => unknown) | undefined) => {
    const once = attrs[`${name}Once`];
    const pending = typeof once === "function" && !fired.has(name);
    if (!pending) {
      return declared;
    }
    return (detail: Detail) => {
      fired.add(name);
      const results = [declared?.(detail), (once as (detail: Detail) => unknown)(detail)];
      return Promise.all(results);
    };
  };
}
