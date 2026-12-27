import { ZitadelAuthError } from "../failure/failure.ts";
import { base64Url, fromBase64Url } from "../jose/jose.ts";
import type { ZitadelSecret } from "./token.ts";

const encoder = new TextEncoder();

/**
 * Encryption with the configured secrets. The first secret encrypts and all of
 * them decrypt. The format is equal in all Zitadel auth libraries:
 *
 * `base64url(0x01 || nonce[12] || AES-256-GCM(plain, aad = purpose))` with
 * `key = HKDF-SHA256(secret, no salt, info = "zitadel/v1/" + purpose, 32 bytes)`.
 *
 * @example
 * ```ts
 * const sealer = new ZitadelSealer([ZitadelSecret.from("a secret of at least 32 bytes ...")]);
 * const sealed = await sealer.seal("session", "text");
 * ```
 */
export class ZitadelSealer {
  readonly #secrets: readonly ZitadelSecret[];

  constructor(secrets: readonly ZitadelSecret[]) {
    if (secrets.length === 0 || secrets.some((one) => encoder.encode(one.reveal()).length < 32)) {
      throw new ZitadelAuthError("config_invalid", { field: "secrets" });
    }
    this.#secrets = Object.freeze([...secrets]);
    Object.freeze(this);
  }

  async seal(purpose: string, plain: string): Promise<string> {
    const nonce = crypto.getRandomValues(new Uint8Array(12));
    const key = await derive(this.#secrets[0] as ZitadelSecret, purpose);
    const sealed = new Uint8Array(
      await crypto.subtle.encrypt(
        { name: "AES-GCM", iv: nonce, additionalData: encoder.encode(purpose) },
        key,
        encoder.encode(plain),
      ),
    );
    const out = new Uint8Array(13 + sealed.length);
    out[0] = 1;
    out.set(nonce, 1);
    out.set(sealed, 13);
    return base64Url(out);
  }

  /**
   * The text, or `undefined` if it was changed, is foreign, or has another purpose.
   */
  async open(purpose: string, value: string): Promise<string | undefined> {
    let raw: Uint8Array<ArrayBuffer>;
    try {
      raw = fromBase64Url(value);
    } catch {
      return undefined;
    }
    if (raw.length < 29 || raw[0] !== 1) {
      return undefined;
    }
    for (const secret of this.#secrets) {
      try {
        const plain = await crypto.subtle.decrypt(
          { name: "AES-GCM", iv: raw.slice(1, 13), additionalData: encoder.encode(purpose) },
          await derive(secret, purpose),
          raw.slice(13),
        );
        return new TextDecoder().decode(plain);
      } catch {
        // Another secret may open it.
      }
    }
    return undefined;
  }
}

async function derive(secret: ZitadelSecret, purpose: string): Promise<CryptoKey> {
  const material = await crypto.subtle.importKey(
    "raw",
    encoder.encode(secret.reveal()),
    "HKDF",
    false,
    ["deriveKey"],
  );
  return crypto.subtle.deriveKey(
    {
      name: "HKDF",
      hash: "SHA-256",
      salt: new Uint8Array(),
      info: encoder.encode(`zitadel/v1/${purpose}`),
    },
    material,
    { name: "AES-GCM", length: 256 },
    false,
    ["encrypt", "decrypt"],
  );
}
