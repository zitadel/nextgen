import type { Plugin } from "../plugin.js";

/**
 * Connects a store to the other tabs of the site: a mutation's message is sent to them, and a message
 * from them makes the store read again.
 *
 * @typeParam M - The messages the tabs exchange.
 */
export class BroadcastPlugin<M> implements Plugin<M> {
  private readonly name: string;

  /**
   * @param name - The name of the channel the tabs share.
   */
  constructor(name: string) {
    this.name = name;
  }

  /**
   * @param refresh - Makes the store read its data again.
   * @returns Closes the channel.
   */
  start(refresh: () => void): () => void {
    const channel = new BroadcastChannel(this.name);
    channel.addEventListener("message", refresh);
    return () => {
      channel.close();
    };
  }

  /**
   * @param message - Sent to the other tabs.
   */
  changed(message: M): void {
    const channel = new BroadcastChannel(this.name);
    channel.postMessage(message);
    channel.close();
  }
}
