/**
 * Forwards a widget event's detail to the app callback, and registers the callback's returned
 * promise — from an `async` handler — on the detail's `waitUntil`.
 *
 * The three navigating events (flow-complete, flow-redirect, signout) then wait for it before the
 * widget navigates; the other events carry no `waitUntil`, so the call is a no-op. It has to run
 * synchronously inside the listener, which is why the components take the callbacks as props and
 * call them themselves instead of declaring `emits`: an `emit` hands the detail on and drops
 * whatever the handler returns, so a promise registered afterwards would arrive too late. Vue
 * turns a template listener such as `@signout="onSignout"` into the `onSignout` prop, so a
 * template that was written against the events keeps working unchanged.
 *
 * @typeParam Detail - The detail type of the event.
 * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
 * @param handler - The app's callback prop, or `undefined` when it is unset.
 *
 * @example
 * ```ts
 * h(widgetTags.logout, {
 *   onZitadelSignout: (event: Event) => withDetail(event, props.onSignout),
 * });
 * ```
 */
export function withDetail<Detail>(
  event: Event,
  handler: ((detail: Detail) => unknown) | undefined,
): void {
  if (!(event instanceof CustomEvent) || !handler || !event.detail) {
    return;
  }
  const result = handler(event.detail);
  event.detail.waitUntil?.(result);
}

/**
 * Resolves the callback for one widget event, so a `.once` template listener keeps working.
 *
 * Vue compiles `@flow-complete="h"` to the `onFlowComplete` prop, which the component declares, but
 * it compiles `@flow-complete.once="h"` to `onFlowCompleteOnce` alone. That key is not a declared
 * prop, so it arrives in `attrs` and nothing would ever read it: with an `emits` option Vue's own
 * `emit` resolved the suffix, and these components call the callback directly instead, to forward
 * what it returns to the detail's `waitUntil`. The returned lookup therefore falls back to the
 * `Once` key and fires it at most once per component instance.
 *
 * @param attrs - The component's `attrs`, which carry the undeclared `on<Event>Once` keys.
 * @returns A lookup that takes an event's callback name and the declared prop, and answers with the
 *   callback to run, or `undefined` when the app bound none.
 *
 * @example
 * ```ts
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
    if (declared) {
      return declared;
    }
    const once = attrs[`${name}Once`];
    if (typeof once !== "function" || fired.has(name)) {
      return undefined;
    }
    return (detail: Detail) => {
      fired.add(name);
      return (once as (detail: Detail) => unknown)(detail);
    };
  };
}
