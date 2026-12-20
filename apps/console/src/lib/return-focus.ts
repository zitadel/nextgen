import type { RefObject } from "react";

/**
 * An overlay's `onCloseAutoFocus` that focuses `target`, the button of the
 * menu that opened it. Without a target the overlay focuses its own trigger.
 */
export function returnFocusTo(target?: RefObject<HTMLElement | null>) {
  return (
    target &&
    ((event: Event) => {
      event.preventDefault();
      target.current?.focus();
    })
  );
}
