import { atom, onMount, type ReadableAtom } from "nanostores";

import type { Plugin } from "./plugin.js";
import { BroadcastPlugin, type Transport } from "./plugins/broadcast.js";
import { FocusPlugin } from "./plugins/focus.js";

/**
 * What a store knows right now.
 *
 * @typeParam T - The data the store holds.
 */
export type Snapshot<T> =
  | {
      readonly status: "loading";
      readonly data: undefined;
      readonly error: undefined;
      readonly refreshing: boolean;
    }
  | {
      readonly status: "ready";
      readonly data: T;
      readonly error: undefined;
      readonly refreshing: boolean;
    }
  | {
      readonly status: "failed";
      readonly data: T | undefined;
      readonly error: unknown;
      readonly refreshing: boolean;
    };

/**
 * What to do once a mutation's action is done.
 *
 * @typeParam T - The data the store holds.
 * @typeParam M - The messages the store's plugins take.
 */
export type MutateOptions<T, M> = {
  /**
   * Handed to every plugin.
   */
  readonly messages?: readonly M[];
  /**
   * Returns the data to show instead of reading it again, or `undefined` to read it.
   */
  readonly result?: () => T | undefined;
};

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
    refreshing: false,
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
      void Promise.resolve().then(() => {
        if (!this.request) {
          void this.load();
        }
      });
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
   * @param transport - The line to the other tabs.
   * @returns The plugin.
   */
  static broadcast<M>(transport: Transport<M>): Plugin<M> {
    return new BroadcastPlugin<M>(transport);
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
   * Reads the data, or joins the read that is already running. It does not show that it reads, and a
   * retry of a read that never succeeded changes nothing if it fails again. It never rejects.
   */
  async load(): Promise<void> {
    const request = this.request ?? Promise.resolve().then(this.fetcher);
    this.request = request;
    try {
      const data = await request;
      if (this.request === request) {
        this.request = null;
        this.state.set(
          Object.freeze({ status: "ready", data, error: undefined, refreshing: false }),
        );
      }
    } catch (error) {
      if (this.request === request) {
        this.request = null;
        const held = this.state.value;
        if (held?.status !== "failed" || held.data !== undefined || held.refreshing) {
          this.state.set(
            Object.freeze({ status: "failed", data: held?.data, error, refreshing: false }),
          );
        }
      }
    }
  }

  /**
   * Reads the data again and shows that it does. A read that is already running is dropped, because
   * its answer is old. It never rejects.
   */
  async refresh(): Promise<void> {
    this.request = null;
    const loading = this.load();
    const held = this.state.value;
    if (held && held.status !== "loading") {
      this.state.set(Object.freeze({ ...held, refreshing: true }));
    }
    await loading;
    await this.idle();
  }

  /**
   * Waits until no read is running, however many reads replace one another meanwhile.
   */
  async idle(): Promise<void> {
    const request = this.request;
    if (!request) {
      return;
    }
    await request.then(
      () => undefined,
      () => undefined,
    );
    await this.idle();
  }

  /**
   * Waits until no read is running, and reads if nothing was ever read successfully. It never
   * rejects.
   */
  async settled(): Promise<void> {
    if (
      !this.request &&
      this.state.value?.data === undefined &&
      this.state.value?.status !== "ready"
    ) {
      await this.load();
    }
    await this.idle();
  }

  /**
   * Shows `data` as the answer. A read that is running is dropped.
   *
   * @param data - The new data.
   */
  set(data: T): void {
    this.request = null;
    const held = this.state.value;
    if (held?.status === "ready" && held.data === data && !held.refreshing) {
      return;
    }
    this.state.set(Object.freeze({ status: "ready", data, error: undefined, refreshing: false }));
  }

  /**
   * Forgets the answer, so nothing is shown until the next read.
   */
  reset(): void {
    this.request = null;
    this.state.set(
      Object.freeze({ status: "loading", data: undefined, error: undefined, refreshing: false }),
    );
  }

  /**
   * Runs an action that changes the data on the server, then reads the data again, unless
   * `options.result` already knows it.
   *
   * @param action - The change.
   * @param options - What to tell the plugins, and what to show.
   * @returns What the action returned.
   * @throws What the action threw. Nothing is read and no plugin is told.
   */
  async mutate<R>(action: () => Promise<R>, options: MutateOptions<T, M> = {}): Promise<R> {
    const value = await action();
    for (const message of options.messages ?? []) {
      for (const plugin of this.plugins) {
        plugin.changed(message);
      }
    }
    const known = options.result?.();
    if (known === undefined) {
      void this.refresh();
    } else {
      this.set(known);
    }
    return value;
  }
}
