import { type ZitadelCallOptions, type ZitadelClock, systemClock } from "../port/port.ts";

/**
 * What the MCP client keeps: registrations, login attempts and tokens.
 */
export interface ZitadelTokenStore {
  get(key: string, options?: ZitadelCallOptions): Promise<string | undefined>;

  put(key: string, value: string, lifeSeconds: number, options?: ZitadelCallOptions): Promise<void>;

  /**
   * Reads and deletes in one atomic step.
   */
  take(key: string, options?: ZitadelCallOptions): Promise<string | undefined>;
}

const maxMemoryRecords = 100_000;
const maxMemoryRecordsPerUser = 100;

let insertOwned: (
  store: ZitadelMemoryTokenStore,
  owner: string,
  key: string,
  value: string,
  lifeSeconds: number,
) => void;

export function putOwned(
  store: ZitadelMemoryTokenStore,
  owner: string,
  key: string,
  value: string,
  lifeSeconds: number,
): void {
  insertOwned(store, owner, key, value, lifeSeconds);
}

/**
 * A token store in memory. Everything in it is lost on restart. It keeps at most 100 records per user and 100000 in total; when a limit is reached, the oldest record is dropped.
 *
 * @example
 * ```ts
 * const store = new ZitadelMemoryTokenStore();
 * ```
 */
export class ZitadelMemoryTokenStore implements ZitadelTokenStore {
  readonly #entries = new Map<
    string,
    { value: string; until: number; owner: string | undefined }
  >();
  readonly #byUser = new Map<string, Set<string>>();
  readonly #clock: ZitadelClock;

  static {
    insertOwned = (store, owner, key, value, lifeSeconds) =>
      store.#insert(owner, key, value, lifeSeconds);
  }

  constructor(options: { readonly clock?: ZitadelClock | undefined } = {}) {
    this.#clock = options.clock ?? systemClock;
  }

  async get(key: string): Promise<string | undefined> {
    const entry = this.#entries.get(key);
    if (entry !== undefined && entry.until <= this.#clock.now().getTime()) {
      this.#remove(key);
      return undefined;
    }
    return entry?.value;
  }

  async put(key: string, value: string, lifeSeconds: number): Promise<void> {
    this.#insert(undefined, key, value, lifeSeconds);
  }

  async take(key: string): Promise<string | undefined> {
    const value = this.get(key);
    this.#remove(key);
    return value;
  }

  #insert(owner: string | undefined, key: string, value: string, lifeSeconds: number): void {
    this.#remove(key);
    const owned = owner === undefined ? undefined : this.#byUser.get(owner);
    if (owned !== undefined && owned.size >= maxMemoryRecordsPerUser) {
      const [oldest] = owned;
      if (oldest !== undefined) {
        this.#remove(oldest);
      }
    }
    if (this.#entries.size >= maxMemoryRecords) {
      const [oldest] = this.#entries.keys();
      if (oldest !== undefined) {
        this.#remove(oldest);
      }
    }
    this.#entries.set(key, {
      value,
      until: this.#clock.now().getTime() + lifeSeconds * 1000,
      owner,
    });
    if (owner !== undefined) {
      this.#byUser.set(owner, (this.#byUser.get(owner) ?? new Set<string>()).add(key));
    }
  }

  #remove(key: string): void {
    const owner = this.#entries.get(key)?.owner;
    this.#entries.delete(key);
    if (owner === undefined) {
      return;
    }
    const owned = this.#byUser.get(owner);
    owned?.delete(key);
    if (owned?.size === 0) {
      this.#byUser.delete(owner);
    }
  }
}
