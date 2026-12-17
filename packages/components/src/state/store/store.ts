import { atom, onMount, type ReadableAtom } from "nanostores";

import type { Plugin } from "./plugin.js";
import { BroadcastPlugin } from "./plugins/broadcast.js";
import { FocusPlugin } from "./plugins/focus.js";

/**
 * What a store knows right now.
 *
 * @typeParam T - The data the store holds.
 */
export type Snapshot<T> =
  | { readonly status: "loading"; readonly data: undefined; readonly error: undefined }
  | { readonly status: "ready"; readonly data: T; readonly error: undefined }
  | { readonly status: "failed"; readonly data: T | undefined; readonly error: unknown };

/**
 * A generic store of one piece of remote data. It knows how to read, share and re-read the data, and
 * nothing about what the data is. Abilities such as talking to other tabs are added as plugins.
 *
 * @typeParam T - The data the store holds.
 * @typeParam M - The messages a mutation can carry. A store with no plugins accepts none.
 */
export class Store<T, M = never> {
  private readonly state = atom<Snapshot<T>>({
    status: "loading",
    data: undefined,
    error: undefined,
  });

  private readonly fetcher: () => Promise<T>;

  private readonly plugins: readonly Plugin<M>[];

  private request: Promise<T> | null = null;

  /**
   * @param options - How to read the data, and which plugins to run.
   */
  constructor(options: {
    readonly fetch: () => Promise<T>;
    readonly plugins?: readonly Plugin<M>[];
  }) {
    this.fetcher = options.fetch;
    this.plugins = options.plugins ?? [];
    onMount(this.state, () => {
      void this.load();
      const stops = this.plugins.map((plugin) => {
        return plugin.start(() => {
          void this.refresh();
        });
      });
      return () => {
        stops.forEach((stop) => {
          stop();
        });
      };
    });
  }

  /**
   * The plugin that keeps a store in step with the other tabs.
   *
   * @param name - The name of the channel the tabs share.
   * @returns The plugin.
   */
  static broadcast<M>(name: string): Plugin<M> {
    return new BroadcastPlugin<M>(name);
  }

  /**
   * The plugin that reads again when the user comes back to the tab.
   *
   * @returns The plugin.
   */
  static refetchOnFocus(): Plugin<unknown> {
    return new FocusPlugin();
  }

  /**
   * The snapshot as a nanostores atom, so any framework binding for nanostores works with it.
   */
  get snapshot(): ReadableAtom<Snapshot<T>> {
    return this.state;
  }

  /**
   * Reads the data, or joins the read that is already running.
   */
  async load(): Promise<void> {
    const request = this.request ?? this.fetcher();
    this.request = request;
    try {
      const data = await request;
      if (this.request === request) {
        this.state.set({ status: "ready", data, error: undefined });
      }
    } catch (error) {
      if (this.request === request) {
        this.state.set({ status: "failed", data: this.state.value?.data, error });
      }
    } finally {
      if (this.request === request) {
        this.request = null;
      }
    }
  }

  /**
   * Reads the data again. A read that is already running is dropped, because its answer is old.
   */
  refresh(): Promise<void> {
    this.request = null;
    return this.load();
  }

  /**
   * Runs an action that changes the data on the server, then reads the data again.
   *
   * @param action - The change.
   * @param messages - Handed to every plugin once the change is made.
   * @returns What the action returned.
   * @throws What the action threw. Nothing is read and no plugin is told.
   */
  async mutate<R>(action: () => Promise<R>, ...messages: readonly M[]): Promise<R> {
    const result = await action();
    for (const message of messages) {
      for (const plugin of this.plugins) {
        plugin.changed(message);
      }
    }
    await this.refresh();
    return result;
  }
}
