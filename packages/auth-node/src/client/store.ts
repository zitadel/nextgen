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

/**
 * A token store in memory. Everything in it is lost on restart.
 *
 * @example
 * ```ts
 * const store = new ZitadelMemoryTokenStore();
 * ```
 */
export class ZitadelMemoryTokenStore implements ZitadelTokenStore {
  readonly #entries = new Map<string, { value: string; until: number }>();
  readonly #clock: ZitadelClock;

  constructor(options: { readonly clock?: ZitadelClock | undefined } = {}) {
    this.#clock = options.clock ?? systemClock;
  }

  async get(key: string): Promise<string | undefined> {
    const entry = this.#entries.get(key);
    if (entry !== undefined && entry.until <= this.#clock.now().getTime()) {
      this.#entries.delete(key);
      return undefined;
    }
    return entry?.value;
  }

  async put(key: string, value: string, lifeSeconds: number): Promise<void> {
    this.#entries.set(key, { value, until: this.#clock.now().getTime() + lifeSeconds * 1000 });
  }

  async take(key: string): Promise<string | undefined> {
    const value = this.get(key);
    this.#entries.delete(key);
    return value;
  }
}
