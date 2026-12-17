/**
 * An optional ability that a store can be given.
 *
 * @typeParam M - The messages a mutation can hand to the plugin.
 */
export interface Plugin<M> {
  /**
   * Called when the store gets its first subscriber.
   *
   * @param refresh - Makes the store read its data again.
   * @returns Called when the store loses its last subscriber.
   */
  start(refresh: () => void): () => void;
  /**
   * Called after a mutation that carried a message.
   *
   * @param message - What the mutation said.
   */
  changed(message: M): void;
}
