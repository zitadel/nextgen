import { onMount } from "nanostores";

import type { Store } from "./store.js";

/**
 * Makes a store read again whenever a signal arrives, for as long as the store has a subscriber.
 *
 * @param store - The store to refresh.
 * @param listen - Starts listening for the signal and returns the function that stops it.
 */
export function refreshOn<T>(store: Store<T>, listen: (signal: () => void) => () => void): void {
  onMount(store.snapshot, () => {
    return listen(() => {
      void store.refresh();
    });
  });
}
