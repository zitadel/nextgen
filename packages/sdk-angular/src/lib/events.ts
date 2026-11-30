/**
 * Forwards a widget event's detail to the app callback, and registers the callback's returned
 * promise — from an `async` handler — on the detail's `waitUntil`.
 *
 * The three navigating events (flow-complete, flow-redirect, signout) then wait for it before the
 * widget navigates; the other events carry no `waitUntil`, so the call is a no-op. It must run
 * synchronously inside the listener, which is why the components call the app's callback
 * themselves instead of emitting an Angular `output()`: an output hands the detail to its
 * subscribers and drops whatever they return, so a promise registered after the listener returned
 * would arrive too late.
 *
 * @typeParam Detail - The detail type of the event.
 * @param event - The DOM event; anything that is not a `CustomEvent` is ignored.
 * @param handler - The app's callback input, or `undefined` when it is unset.
 *
 * @example
 * ```ts
 * onSignoutEvent(event: Event): void {
 *   withDetail(event, this.onSignout());
 * }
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
