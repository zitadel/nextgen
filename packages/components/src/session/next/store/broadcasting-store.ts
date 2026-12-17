import type { Snapshot, Store } from "./store.js";

/**
 * What a caller can say about a change.
 *
 * @typeParam M - The messages that can be sent to other tabs.
 */
export type BroadcastOptions<M> = {
  /**
   * The message for the other tabs. Leave it out and they are not told.
   */
  readonly broadcast?: M;
};

/**
 * Wraps any store and adds other tabs to it: a message from another tab reads the data again, and a
 * mutation can send one. Everything else goes straight to the wrapped store.
 *
 * @typeParam T - The data the store holds.
 * @typeParam M - The messages that can be sent to other tabs.
 */
export class BroadcastingStore<T, M> implements Store<T, BroadcastOptions<M>> {
  private readonly inner: Store<T>;

  private readonly channel: BroadcastChannel;

  /**
   * @param inner - The store to wrap.
   * @param name - The name of the channel the tabs share.
   */
  constructor(inner: Store<T>, name: string) {
    this.inner = inner;
    this.channel = new BroadcastChannel(name);
    this.channel.addEventListener("message", () => {
      void this.inner.refresh();
    });
  }

  /**
   * @returns The current snapshot.
   */
  get(): Snapshot<T> {
    return this.inner.get();
  }

  /**
   * @param listener - Called now, and after each change.
   * @returns The function that stops listening.
   */
  subscribe(listener: (snapshot: Snapshot<T>) => void): () => void {
    return this.inner.subscribe(listener);
  }

  /**
   * Reads the data again, in this tab only.
   */
  refresh(): Promise<void> {
    return this.inner.refresh();
  }

  /**
   * @param action - The change.
   * @param options - Whether to tell the other tabs, and what.
   * @returns What the action returned.
   */
  async mutate<R>(action: () => Promise<R>, options: BroadcastOptions<M> = {}): Promise<R> {
    const result = await this.inner.mutate(action);
    if (options.broadcast !== undefined) {
      this.channel.postMessage(options.broadcast);
    }
    return result;
  }
}
