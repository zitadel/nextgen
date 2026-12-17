import type { Plugin } from "../plugin.js";

/**
 * The line to the other tabs that a {@link BroadcastPlugin} uses.
 *
 * @typeParam M - The messages the tabs exchange.
 */
export interface Transport<M> {
  /**
   * @param listener - Called when another tab says that the data changed.
   * @returns The function that stops listening.
   */
  listen(listener: () => void): () => void;
  /**
   * @param message - Sent to the other tabs.
   */
  send(message: M): void;
}

/**
 * Keeps a store in step with the other tabs: a mutation's message is sent to them, and a message from
 * them makes the store read again.
 *
 * @typeParam M - The messages the tabs exchange.
 */
export class BroadcastPlugin<M> implements Plugin<M> {
  private readonly transport: Transport<M>;

  /**
   * @param transport - The line to the other tabs.
   */
  constructor(transport: Transport<M>) {
    this.transport = transport;
  }

  /**
   * @param refresh - Makes the store read its data again.
   * @returns Stops listening.
   */
  start(refresh: () => void): () => void {
    return this.transport.listen(refresh);
  }

  /**
   * @param message - Sent to the other tabs.
   */
  changed(message: M): void {
    this.transport.send(message);
  }
}
