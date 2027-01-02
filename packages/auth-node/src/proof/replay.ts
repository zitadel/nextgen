import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelCache, ZitadelCallOptions, ZitadelQuota } from "../port/port.ts";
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
   * @param options.quota counts the value against an owner. A new value of an
   * owner that is at the limit is refused.
   * @throws ZitadelAuthError `store_unavailable`, or `proof_limit_reached`.
   */
  async first(
    kind: string,
    value: string,
    lifeSeconds: number,
    options?: ZitadelCallOptions & { readonly quota?: ZitadelQuota | undefined },
  ): Promise<boolean> {
    const key = `zitadel:replay:${kind}:${await digest(value)}`;
    const life = Math.max(lifeSeconds, 1);
    const quota = options?.quota && {
      owner: `zitadel:replay:owner:${await digest(options.quota.owner)}`,
      limit: options.quota.limit,
    };
    let outcome: unknown;
    try {
      if (quota === undefined) {
        return await this.#cache.addIfAbsent(key, life, options);
      }
      outcome = await this.#cache.addWithinLimit(key, life, quota, { signal: options?.signal });
    } catch (cause) {
      if (cause instanceof ZitadelAuthError) {
        throw cause;
      }
      throw new ZitadelAuthError("store_unavailable", {}, { cause });
    }
    if (outcome === "added") {
      return true;
    }
    if (outcome === "present") {
      return false;
    }
    throw new ZitadelAuthError(
      outcome === "over_limit" ? "proof_limit_reached" : "store_unavailable",
      {},
    );
  }
}

/**
 * The base64url of the SHA-256 of the value.
 */
async function digest(value: string): Promise<string> {
  const sum = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(value));
  return base64Url(new Uint8Array(sum));
}
