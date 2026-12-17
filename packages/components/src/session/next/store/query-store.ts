import { atom, onMount } from "nanostores";

import type { Snapshot, Store } from "./store.js";

/**
 * The base store: a nanostores atom filled by one fetch function. It knows nothing about sessions,
 * tabs or events.
 *
 * @typeParam T - The data the store holds.
 */
export class QueryStore<T> implements Store<T> {
  private readonly state = atom<Snapshot<T>>({
    data: null,
    error: null,
    loading: true,
  });

  private readonly fetcher: () => Promise<T>;

  private request: Promise<T> | null = null;

  /**
   * @param fetcher - Reads the data. It runs when the first subscriber arrives.
   */
  constructor(fetcher: () => Promise<T>) {
    this.fetcher = fetcher;
    onMount(this.state, () => {
      void this.refresh();
    });
  }

  /**
   * @returns The current snapshot.
   */
  get(): Snapshot<T> {
    return this.state.get();
  }

  /**
   * @param listener - Called now, and after each change.
   * @returns The function that stops listening.
   */
  subscribe(listener: (snapshot: Snapshot<T>) => void): () => void {
    return this.state.subscribe(listener);
  }

  /**
   * Reads the data again. If a newer read starts before this one answers, this answer is dropped.
   */
  async refresh(): Promise<void> {
    const request = this.fetcher();
    this.request = request;
    this.state.set({
      ...this.state.value!,
      loading: true,
    });
    try {
      const data = await request;
      if (this.request === request) {
        this.state.set({
          data,
          error: null,
          loading: false,
        });
      }
    } catch (error) {
      if (this.request === request) {
        this.state.set({
          ...this.state.value!,
          error,
          loading: false,
        });
      }
    }
  }

  /**
   * @param action - The change.
   * @returns What the action returned, once the data was read again.
   */
  async mutate<R>(action: () => Promise<R>): Promise<R> {
    const result = await action();
    await this.refresh();
    return result;
  }
}
