import { publishCache } from "../telemetry/channel.ts";
import { ZitadelAuthError } from "../failure/failure.ts";

/**
 * The cancellation of a call that waits.
 */
export interface ZitadelCallOptions {
  readonly signal?: AbortSignal | undefined;
}

/**
 * Short-lived values with an expiry for each entry. `addIfAbsent` is atomic.
 * An implementation is safe for parallel use.
 */
export interface ZitadelCache {
  get(key: string, options?: ZitadelCallOptions): Promise<string | undefined>;

  put(key: string, value: string, lifeSeconds: number, options?: ZitadelCallOptions): Promise<void>;

  addIfAbsent(key: string, lifeSeconds: number, options?: ZitadelCallOptions): Promise<boolean>;
}

/**
 * The current time. Tests replace it to check expiry.
 */
export interface ZitadelClock {
  now(): Date;
}

/**
 * The system time.
 */
export const systemClock: ZitadelClock = Object.freeze({
  now(): Date {
    return new Date();
  },
});

/**
 * Lets one worker at a time do a job for one key. The job receives a signal that
 * aborts when the lease ends, and must stop before it writes. A wait that runs
 * out gives `store_unavailable`.
 */
export interface ZitadelLocker {
  withLock<T>(
    key: string,
    job: (signal: AbortSignal) => Promise<T>,
    options: {
      readonly leaseSeconds: number;
      readonly waitSeconds: number;
      readonly signal?: AbortSignal | undefined;
    },
  ): Promise<T>;
}

interface Entry {
  readonly value: string;
  readonly until: number;
  readonly marker?: boolean;
}

/**
 * A cache in memory, for one process. When it is full, `put` drops the oldest
 * entry, and `addIfAbsent` refuses with `store_unavailable`, so a used proof is
 * never forgotten early.
 *
 * @example
 * ```ts
 * const cache = new ZitadelMemoryCache({ maxEntries: 1000 });
 * ```
 */
export class ZitadelMemoryCache implements ZitadelCache {
  readonly #entries = new Map<string, Entry>();
  readonly #clock: ZitadelClock;
  readonly #maxEntries: number;

  constructor(
    options: {
      readonly maxEntries?: number | undefined;
      readonly clock?: ZitadelClock | undefined;
    } = {},
  ) {
    this.#maxEntries = options.maxEntries ?? 100_000;
    this.#clock = options.clock ?? systemClock;
    if (!Number.isInteger(this.#maxEntries) || this.#maxEntries < 1) {
      throw new ZitadelAuthError("config_invalid", { field: "maxEntries" });
    }
  }

  async get(key: string, options?: ZitadelCallOptions): Promise<string | undefined> {
    options?.signal?.throwIfAborted();
    return this.#live(key)?.value;
  }

  async put(
    key: string,
    value: string,
    lifeSeconds: number,
    options?: ZitadelCallOptions,
  ): Promise<void> {
    options?.signal?.throwIfAborted();
    this.#entries.delete(key);
    this.#sweep();
    if (this.#entries.size >= this.#maxEntries) {
      this.#evictValue();
    }
    this.#entries.set(key, { value, until: this.#clock.now().getTime() + lifeSeconds * 1000 });
  }

  async addIfAbsent(
    key: string,
    lifeSeconds: number,
    options?: ZitadelCallOptions,
  ): Promise<boolean> {
    options?.signal?.throwIfAborted();
    if (this.#live(key) !== undefined) {
      return false;
    }
    this.#sweep();
    if (this.#entries.size >= this.#maxEntries) {
      throw new ZitadelAuthError("store_unavailable", {});
    }
    this.#entries.set(key, {
      value: "",
      marker: true,
      until: this.#clock.now().getTime() + lifeSeconds * 1000,
    });
    return true;
  }

  #live(key: string): Entry | undefined {
    const entry = this.#entries.get(key);
    if (entry !== undefined && entry.until <= this.#clock.now().getTime()) {
      this.#entries.delete(key);
      return undefined;
    }
    return entry;
  }

  /**
   * Drops the oldest value that `put` stored. A marker is never dropped early.
   */
  #evictValue(): void {
    for (const [key, entry] of this.#entries) {
      if (entry.marker !== true) {
        this.#entries.delete(key);
        return;
      }
    }
    throw new ZitadelAuthError("store_unavailable", {});
  }

  #sweep(): void {
    if (this.#entries.size < this.#maxEntries) {
      return;
    }
    for (const key of [...this.#entries.keys()]) {
      this.#live(key);
    }
  }
}

/**
 * A lock for each key in one process. With several servers, pass a shared locker.
 *
 * @example
 * ```ts
 * await new ZitadelMemoryLocker().withLock("session", job, { leaseSeconds: 10, waitSeconds: 5 });
 * ```
 */
export class ZitadelMemoryLocker implements ZitadelLocker {
  readonly #tails = new Map<string, Promise<void>>();

  async withLock<T>(
    key: string,
    job: (signal: AbortSignal) => Promise<T>,
    options: {
      readonly leaseSeconds: number;
      readonly waitSeconds: number;
      readonly signal?: AbortSignal | undefined;
    },
  ): Promise<T> {
    options.signal?.throwIfAborted();
    const previous = this.#tails.get(key) ?? Promise.resolve();
    const released = Promise.withResolvers<void>();
    const tail = previous.then(() => released.promise);
    this.#tails.set(key, tail);
    try {
      await wait(previous, options.waitSeconds, options.signal);
      const lease = AbortSignal.timeout(options.leaseSeconds * 1000);
      return await job(
        options.signal === undefined ? lease : AbortSignal.any([options.signal, lease]),
      );
    } finally {
      released.resolve();
      // A waiter that gave up resolves only its own turn. The entry stays until every
      // earlier holder has finished, so a later caller never runs next to one.
      void tail.then(() => {
        if (this.#tails.get(key) === tail) {
          this.#tails.delete(key);
        }
      });
    }
  }
}

function wait(
  previous: Promise<void>,
  seconds: number,
  signal: AbortSignal | undefined,
): Promise<void> {
  return new Promise((resolve, reject) => {
    const stop = (): void => reject(signal?.reason);
    const timer = setTimeout(
      () => reject(new ZitadelAuthError("store_unavailable", {})),
      seconds * 1000,
    );
    signal?.addEventListener("abort", stop, { once: true });
    void previous.then(() => {
      clearTimeout(timer);
      signal?.removeEventListener("abort", stop);
      resolve();
    });
  });
}

/**
 * The shared services that every part receives. It holds no secrets.
 */
export interface ZitadelServices {
  readonly fetch: typeof fetch;
  readonly clock: ZitadelClock;
  readonly random: Pick<Crypto, "getRandomValues">;
  readonly cache: ZitadelCache;
  readonly locker: ZitadelLocker;
  readonly timeoutMs: number;
  readonly waitUntil?: ((work: Promise<unknown>) => void) | undefined;
}

/**
 * Fills every service that was not passed with its default.
 *
 * @example
 * ```ts
 * const services = createServices({ timeoutMs: 5000 });
 * ```
 */
// Reports lookups and repeated proofs. Only the kind in the key is read.
function counted(cache: ZitadelCache): ZitadelCache {
  const kind = (key: string) => key.split(":");
  return {
    async get(key, options) {
      const value = await cache.get(key, options);
      const [prefix, name] = kind(key);
      if (prefix === "zitadel" && name !== undefined) {
        publishCache(name, value === undefined ? "miss" : "hit");
      }
      return value;
    },
    put: (key, value, lifeSeconds, options) => cache.put(key, value, lifeSeconds, options),
    async addIfAbsent(key, lifeSeconds, options) {
      const added = await cache.addIfAbsent(key, lifeSeconds, options);
      const [, name, proof] = kind(key);
      if (name === "replay" && proof !== undefined && !added) {
        publishCache(proof, "repeated");
      }
      return added;
    },
  };
}

/**
 * The default services with the given parts replaced.
 *
 * @example
 * ```ts
 * const services = createServices({ fetch });
 * ```
 */
export function createServices(
  overrides: { readonly [K in keyof ZitadelServices]?: ZitadelServices[K] | undefined } = {},
): ZitadelServices {
  const clock = overrides.clock ?? systemClock;
  return Object.freeze({
    fetch: overrides.fetch ?? ((input, init) => globalThis.fetch(input, init)),
    clock,
    random: overrides.random ?? globalThis.crypto,
    cache: counted(overrides.cache ?? new ZitadelMemoryCache({ clock })),
    locker: overrides.locker ?? new ZitadelMemoryLocker(),
    timeoutMs: overrides.timeoutMs ?? 10_000,
    waitUntil: overrides.waitUntil,
  });
}
