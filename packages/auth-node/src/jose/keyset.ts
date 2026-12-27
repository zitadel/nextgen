import { ZitadelAttributes } from "../telemetry/telemetry.ts";
import { observe, server } from "../telemetry/channel.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { ZitadelKeyId } from "../identifier/identifier.ts";
import type { ZitadelServices } from "../port/port.ts";
import type { ZitadelPublicKey } from "./jose.ts";

/**
 * What reading keys needs. With a cache, a new process starts with the keys
 * that another process read.
 */
export type ZitadelKeyServices = Pick<ZitadelServices, "fetch" | "clock" | "timeoutMs"> &
  Partial<Pick<ZitadelServices, "cache">>;

/**
 * The signing keys of one server. It caches them, reads them again after ten minutes
 * or for an unknown key ID, and asks at most once in 30 seconds.
 *
 * @example
 * ```ts
 * const keys = new ZitadelKeySet(jwksUri, auth.services);
 * ```
 */
export class ZitadelKeySet {
  readonly #url: string;
  readonly #services: ZitadelKeyServices;
  #keys: readonly ZitadelPublicKey[] = [];
  #readAt = Number.NEGATIVE_INFINITY;
  #triedAt = Number.NEGATIVE_INFINITY;
  #pending: Promise<void> | undefined;

  constructor(url: string, services: ZitadelKeyServices) {
    this.#url = url;
    this.#services = services;
  }

  async keys(keyId?: string): Promise<readonly ZitadelPublicKey[]> {
    const now = this.#services.clock.now().getTime();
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
    } else {
      // A refresh that only renews known keys never delays or fails a check.
      this.#pending?.catch(() => undefined);
    }
    if (this.#keys.length === 0) {
      throw new ZitadelAuthError("server_unavailable", {});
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
        this.#keys = stored === undefined ? [] : publicKeys(stored);
        // A cache that does not have a new key yet must not hide it.
        if (this.#keys.length > 0 && this.#has(keyId)) {
          this.#readAt = now;
          this.#triedAt = Number.NEGATIVE_INFINITY;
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
      const text = await response.text();
      const keys = publicKeys(text);
      if (keys.length === 0 && !Array.isArray((JSON.parse(text) as { keys?: unknown }).keys)) {
        throw new Error("not a key set");
      }
      this.#keys = keys;
      this.#readAt = now;
      // A failing cache only costs another fetch.
      await cache?.put(key, text, 86_400).catch(() => undefined);
    } catch (cause) {
      throw new ZitadelAuthError("server_unavailable", {}, { cause });
    } finally {
      this.#pending = undefined;
    }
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
  return (body?.keys ?? []).flatMap((jwk) => {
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
    return name === undefined || jwk.use === "enc"
      ? []
      : [{ jwk, algorithm: name, keyId: jwk.kid ? ZitadelKeyId.from(jwk.kid) : undefined }];
  });
}
