import { ZitadelAttributes } from "../telemetry/telemetry.ts";
import { observe, server } from "../telemetry/channel.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { ZitadelKeyId } from "../identifier/identifier.ts";
import type { ZitadelServices } from "../port/port.ts";
import { boundedText } from "../metadata/metadata.ts";
import type { ZitadelPublicKey } from "./jose.ts";

/**
 * Gives the key set of a new address the keys of the old one. They stay in use, as stale keys,
 * until the new address has returned a usable set.
 *
 * @internal
 */
export let moveKeys: (from: ZitadelKeySet, to: ZitadelKeySet) => void;

/**
 * The signing keys of one server. It caches them, reads them again after ten minutes
 * or for an unknown key ID, and asks at most once in 30 seconds.
 *
 * @example
 * ```ts
 * const keys = new ZitadelKeySet(jwksUri, {
 *   fetch: auth.fetch,
 *   clock: auth.clock,
 *   timeoutMs: 10_000,
 * });
 * ```
 */
export class ZitadelKeySet {
  static {
    moveKeys = (from, to) => {
      to.#keys = from.#keys;
      to.#fetchedAt = from.#fetchedAt;
    };
  }

  readonly #url: string;
  readonly #services: Pick<ZitadelServices, "fetch" | "clock" | "timeoutMs"> &
    Partial<Pick<ZitadelServices, "cache">>;
  #keys: readonly ZitadelPublicKey[] = [];
  #readAt = Number.NEGATIVE_INFINITY;
  // The last fetch that brought the keys. They are dropped 24 hours later.
  #fetchedAt = Number.NEGATIVE_INFINITY;
  #triedAt = Number.NEGATIVE_INFINITY;
  #pending: Promise<void> | undefined;
  // The error of the last fetch, none after a success.
  #failed: ZitadelAuthError | undefined;

  constructor(
    url: string,
    services: Pick<ZitadelServices, "fetch" | "clock" | "timeoutMs"> &
      Partial<Pick<ZitadelServices, "cache">>,
  ) {
    this.#url = url;
    this.#services = services;
  }

  async keys(keyId?: string): Promise<readonly ZitadelPublicKey[]> {
    const now = this.#services.clock.now().getTime();
    if (this.#keys.length > 0 && now - this.#fetchedAt >= maxAge) {
      this.#keys = [];
      this.#readAt = Number.NEGATIVE_INFINITY;
      if (this.#pending === undefined) {
        this.#triedAt = Number.NEGATIVE_INFINITY;
      }
    }
    const stale = now - this.#readAt > 600_000;
    const unknown = keyId !== undefined && !this.#keys.some((key) => key.keyId === keyId);
    if ((stale || unknown) && now - this.#triedAt > 30_000) {
      this.#triedAt = now;
      const reason = this.#keys.length === 0 ? "start" : unknown ? "unknown_key" : "refresh";
      this.#pending = observe(
        ZitadelAttributes.spanKeysFetch,
        { [ZitadelAttributes.keysReason]: reason, ...server(this.#url) },
        () => this.#read(now, keyId),
      );
    }
    if (this.#pending !== undefined && (this.#keys.length === 0 || unknown)) {
      await this.#pending;
      // That fetch can have read a cache that does not have this key yet.
      if (this.#keys.length > 0 && this.#failed === undefined && !this.#has(keyId)) {
        return this.keys(keyId);
      }
    } else {
      // A refresh that only renews known keys never delays or fails a check.
      this.#pending?.catch(() => undefined);
    }
    if (this.#keys.length === 0) {
      throw new ZitadelAuthError("server_unavailable", {});
    }
    // The key can be a new one that the failed fetch would have brought.
    if (this.#failed !== undefined && !this.#has(keyId)) {
      throw this.#failed;
    }
    return this.#keys;
  }

  #has(keyId: string | undefined): boolean {
    return keyId === undefined || this.#keys.some((key) => key.keyId === keyId);
  }

  async #read(now: number, keyId?: string): Promise<void> {
    const cache = this.#services.cache;
    const key = `zitadel:keys:${this.#url}`;
    try {
      // Only the first load can come from the cache: later ones look for new keys.
      if (cache !== undefined && this.#keys.length === 0 && this.#readAt < 0) {
        const stored = await cache.get(key).catch(() => undefined);
        const at = stored === undefined ? now : fetchedAt(stored, now);
        this.#keys = stored === undefined || now - at >= maxAge ? [] : publicKeys(stored);
        this.#fetchedAt = at;
        // A cache that does not have a new key yet must not hide it.
        if (this.#keys.length > 0 && this.#has(keyId)) {
          this.#readAt = now;
          this.#triedAt = Number.NEGATIVE_INFINITY;
          this.#failed = undefined;
          return;
        }
      }
      const response = await this.#services.fetch(this.#url, {
        headers: { accept: "application/json" },
        redirect: "error",
        signal: AbortSignal.timeout(this.#services.timeoutMs),
      });
      if (!response.ok) {
        throw new Error(`status ${response.status}`);
      }
      const text = await boundedText(response);
      const keys = publicKeys(text);
      if (keys.length === 0) {
        throw new Error("no usable signing key");
      }
      this.#keys = keys;
      this.#readAt = now;
      this.#fetchedAt = now;
      this.#failed = undefined;
      // A failing cache only costs another fetch.
      const stamped = JSON.stringify({
        ...(JSON.parse(text) as object),
        fetched: Math.floor(now / 1000),
      });
      await cache?.put(key, stamped, 86_400).catch(() => undefined);
    } catch (cause) {
      this.#failed = new ZitadelAuthError("server_unavailable", {}, { cause });
      // Without any key the next request tries again.
      if (this.#keys.length === 0) {
        this.#triedAt = Number.NEGATIVE_INFINITY;
      }
      throw this.#failed;
    } finally {
      this.#pending = undefined;
    }
  }
}

// Keys are not used longer than this after the fetch that brought them.
const maxAge = 86_400_000;

// The time of the fetch of a cached set. A set without one is as old as its cache entry allows.
function fetchedAt(stored: string, now: number): number {
  try {
    const { fetched } = JSON.parse(stored) as { fetched?: unknown };
    return typeof fetched === "number" ? fetched * 1000 : now;
  } catch {
    return now;
  }
}

// The signing keys of a key set, without keys of an unknown kind.
function publicKeys(text: string): readonly ZitadelPublicKey[] {
  let body: { keys?: readonly (JsonWebKey & { kid?: string })[] };
  try {
    body = JSON.parse(text) as typeof body;
  } catch {
    return [];
  }
  const entries = Array.isArray(body?.keys) ? body.keys : [];
  return entries.flatMap((jwk) => {
    // An entry that is no object must not disable the other keys.
    if (typeof jwk !== "object" || jwk === null) {
      return [];
    }
    const name =
      jwk.alg ??
      (jwk.kty === "RSA"
        ? "RS256"
        : jwk.crv === "P-256"
          ? "ES256"
          : jwk.crv === "P-384"
            ? "ES384"
            : jwk.crv === "Ed25519"
              ? "EdDSA"
              : undefined);
    const ops: unknown = jwk.key_ops;
    const verifies = ops === undefined || (Array.isArray(ops) && ops.includes("verify"));
    return name === undefined || jwk.use === "enc" || !verifies
      ? []
      : [{ jwk, algorithm: name, keyId: jwk.kid ? ZitadelKeyId.from(jwk.kid) : undefined }];
  });
}
