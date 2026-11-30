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
