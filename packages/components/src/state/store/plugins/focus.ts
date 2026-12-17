import type { Plugin } from "../plugin.js";

/**
 * Makes a store read its data again when the user comes back to the tab.
 */
export class FocusPlugin implements Plugin<unknown> {
  /**
   * @param refresh - Makes the store read its data again.
   * @returns Stops listening.
   */
  start(refresh: () => void): () => void {
    const listener = (): void => {
      if (document.visibilityState === "visible") {
        refresh();
      }
    };
    document.addEventListener("visibilitychange", listener);
    return () => {
      document.removeEventListener("visibilitychange", listener);
    };
  }

  /**
   * A mutation means nothing to this plugin.
   */
  changed(): void {}
}
