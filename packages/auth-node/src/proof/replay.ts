import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelCache, ZitadelCallOptions } from "../port/port.ts";
import { base64Url } from "../jose/jose.ts";

/**
 * Refuses a value that was seen before. With several servers the cache must be
 * shared. A cache that fails gives an error, so that the check fails closed.
 *
 * @example
 * ```ts
 * const guard = new ZitadelReplayGuard(cache);
 * if (!(await guard.first("webhook", body, 300))) {
 *   return new Response(null, { status: 409 });
 * }
 * ```
 */
export class ZitadelReplayGuard {
  readonly #cache: ZitadelCache;

  constructor(cache: ZitadelCache) {
    this.#cache = cache;
  }

  /**
   * Whether the value is new. It is then remembered for the time.
   *
   * @throws ZitadelAuthError `store_unavailable`
   */
  async first(
    kind: string,
    value: string,
    lifeSeconds: number,
    options?: ZitadelCallOptions,
  ): Promise<boolean> {
    const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(value));
    const key = `zitadel:replay:${kind}:${base64Url(new Uint8Array(digest))}`;
    try {
      return await this.#cache.addIfAbsent(key, Math.max(lifeSeconds, 1), options);
    } catch (cause) {
      if (cause instanceof ZitadelAuthError) {
        throw cause;
      }
      throw new ZitadelAuthError("store_unavailable", {}, { cause });
    }
  }
}
