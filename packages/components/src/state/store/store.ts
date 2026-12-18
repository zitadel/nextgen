import { atom, onMount, type ReadableAtom } from "nanostores";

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

const LOADING: Snapshot<never> = Object.freeze({
  status: "loading",
  data: undefined,
  error: undefined,
  refreshing: false,
});

/**
 * A store of one piece of remote data, as one nanostores atom. It reads the data when the first
 * subscriber arrives, shares one read between callers, and lets only the newest read publish.
 *
 * @typeParam T - The data the store holds.
 */
export class Store<T> {
  private readonly atom = atom<Snapshot<T>>(LOADING);

  private readonly fetch: () => Promise<T>;

  /**
   * Counts the reads started. A read publishes only while its number is still the latest.
   */
  private latest = 0;

  /**
   * The read that is running, or `null`.
   */
  private running: Promise<void> | null = null;

  /**
   * Ends the wait on the running read, because a newer read or an answer replaced it.
   */
  private cancel: () => void = () => {};

  /**
   * @param fetch - Reads the data.
   */
  constructor(fetch: () => Promise<T>) {
    this.fetch = fetch;
    onMount(this.atom, () => {
      queueMicrotask(() => {
        if (!this.running) {
          void this.load();
        }
      });
    });
  }

  /**
   * The snapshot as a nanostores atom, so any framework binding for nanostores works with it.
   */
  get snapshot(): ReadableAtom<Snapshot<T>> {
    return this.atom;
  }

  /**
   * Reads the data, or joins the read that is already running. It does not show that it reads. It
   * never rejects.
   */
  load(): Promise<void> {
    return this.running ?? this.read();
  }

  /**
   * Reads the data again and shows that it does. The answer of a read that is already running is
   * old, so it is dropped, and a refresh waiting on it moves on to the newest read. It resolves once no
   * read runs. It never rejects.
   */
  async refresh(): Promise<void> {
    const held = this.current;
    void this.read();
    if (held.status !== "loading") {
      this.atom.set(
        Object.freeze({
          ...held,
          refreshing: true,
        }),
      );
    }
    await this.idle();
  }

  /**
   * Resolves once no read runs, and reads first if nothing was ever answered. It never rejects.
   */
  async settled(): Promise<void> {
    const held = this.current;
    if (!this.running && held.status !== "ready" && held.data === undefined) {
      await this.load();
    }
    await this.idle();
  }

  /**
   * Shows `data` as the answer, without a read. A read that is running is dropped.
   *
   * @param data - The new data.
   */
  show(data: T): void {
    this.drop();
    const held = this.current;
    if (held.status === "ready" && held.data === data && !held.refreshing) {
      return;
    }
    this.atom.set(
      Object.freeze({
        status: "ready",
        data,
        error: undefined,
        refreshing: false,
      }),
    );
  }

  /**
   * Forgets the answer, so nothing is shown until the next read. A read that is running is dropped.
   */
  reset(): void {
    this.drop();
    this.atom.set(Object.freeze({ ...LOADING }));
  }

  /**
   * What the store shows now.
   */
  private get current(): Snapshot<T> {
    return this.atom.value ?? LOADING;
  }

  /**
   * Makes the answer of the running read count for nothing.
   */
  private drop(): void {
    this.cancel();
    this.latest += 1;
    this.running = null;
  }

  /**
   * Starts a read that replaces every read before it. A caller waiting on a replaced read is let go,
   * even when that read never answers.
   *
   * @returns Resolves when that read has published, or when a newer read or an answer replaced it.
   */
  private read(): Promise<void> {
    this.cancel();
    this.latest += 1;
    const mine = this.latest;
    const replaced = new Promise<void>((resolve) => {
      this.cancel = resolve;
    });
    const answered = Promise.resolve()
      .then(() => {
        return this.fetch();
      })
      .then(
        (data) => {
          if (mine === this.latest) {
            this.show(data);
          }
        },
        (error: unknown) => {
          if (mine === this.latest) {
            this.fail(error);
          }
        },
      );
    const run: Promise<void> = Promise.race([answered, replaced]).finally(() => {
      if (this.running === run) {
        this.running = null;
      }
    });
    this.running = run;
    return run;
  }

  /**
   * Shows that a read failed. The same failure of a first read shows nothing new.
   *
   * @param error - Why the read failed.
   */
  private fail(error: unknown): void {
    const held = this.current;
    if (held.status === "failed" && held.data === undefined && !held.refreshing) {
      return;
    }
    this.atom.set(
      Object.freeze({
        status: "failed",
        data: held.data,
        error,
        refreshing: false,
      }),
    );
  }

  /**
   * Waits until no read runs, however many reads replace one another meanwhile.
   */
  private async idle(): Promise<void> {
    while (this.running) {
      await this.running;
    }
  }
}
