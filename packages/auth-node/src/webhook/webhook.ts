import { base64Url } from "../jose/jose.ts";
import type { ZitadelSecret } from "../credential/credential.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { type ZitadelDecrypter, ZitadelJwt, type ZitadelPublicKey } from "../jose/jose.ts";
import { type ZitadelCallOptions, ZitadelMemoryCache, type ZitadelServices } from "../port/port.ts";
import { ZitadelReplayGuard } from "../proof/replay.ts";

/**
 * The options of a {@link ZitadelWebhookVerifier}.
 */
export interface ZitadelWebhookOptions {
  /**
   * The oldest signed call that passes. Default 300.
   */
  readonly toleranceSeconds?: number | undefined;
  /**
   * Default 1 MiB.
   */
  readonly bodyLimit?: number | undefined;
  /**
   * Opens a body that ZITADEL sends as an encrypted JWE. With it, a body that is not
   * encrypted is refused.
   */
  readonly decrypter?: ZitadelDecrypter | undefined;
  /**
   * Refuses a second delivery of the same signed call. Default: a guard in the
   * memory of the process. Several servers need one with a shared cache.
   * `false` turns the check off.
   */
  readonly replay?: ZitadelReplayGuard | false | undefined;
  /**
   * The keys of the issuer, which check the signed JWT inside an encrypted body.
   */
  readonly keys?:
    | ((
        keyId: string | undefined,
      ) => Promise<readonly ZitadelPublicKey[]> | readonly ZitadelPublicKey[])
    | undefined;
}

const fromHex = (hex: string): Uint8Array<ArrayBuffer> | undefined =>
  /^[0-9a-f]{64}$/i.test(hex)
    ? Uint8Array.from(hex.match(/../g) as string[], (pair) => Number.parseInt(pair, 16))
    : undefined;

// Reads every byte, so the time does not tell where two values differ.
function equals(left: Uint8Array, right: Uint8Array): boolean {
  let difference = left.length ^ right.length;
  for (let index = 0; index < left.length; index += 1) {
    difference |= (left[index] as number) ^ (right[index] ?? 0);
  }
  return difference === 0;
}

/**
 * Makes sure that a call of ZITADEL Actions is genuine and recent.
 *
 * @example
 * ```ts
 * const verifier = new ZitadelWebhookVerifier(signingKey, auth);
 * const body = await verifier.verify(request);
 * ```
 */
export class ZitadelWebhookVerifier {
  readonly #key: ZitadelSecret;
  readonly #services: Pick<ZitadelServices, "clock">;
  readonly #options: ZitadelWebhookOptions;
  readonly #replay: ZitadelReplayGuard | undefined;

  constructor(
    signingKey: ZitadelSecret,
    services: Pick<ZitadelServices, "clock">,
    options: ZitadelWebhookOptions = {},
  ) {
    const invalid = (field: string) => new ZitadelAuthError("config_invalid", { field });
    if (!signingKey?.reveal()) {
      throw invalid("signingKey");
    }
    if (!((options.toleranceSeconds ?? 300) > 0)) {
      throw invalid("tolerance");
    }
    if (!((options.bodyLimit ?? 1) > 0)) {
      throw invalid("bodyLimit");
    }
    if ((options.decrypter === undefined) !== (options.keys === undefined)) {
      throw invalid("decrypter");
    }
    this.#key = signingKey;
    this.#services = services;
    this.#options = options;
    this.#replay =
      options.replay === false
        ? undefined
        : (options.replay ??
          new ZitadelReplayGuard(new ZitadelMemoryCache({ clock: services.clock })));
  }

  /**
   * The checked body.
   *
   * @throws ZitadelAuthError `webhook_invalid`
   */
  async verify(request: Request, options?: ZitadelCallOptions): Promise<Uint8Array> {
    const invalid = () => new ZitadelAuthError("webhook_invalid", {});
    options?.signal?.throwIfAborted();
    const tolerance = this.#options.toleranceSeconds ?? 300;
    const header = request.headers.get("zitadel-signature") ?? "";
    const fields = header.split(",").map((part) => part.trim().split("=", 2));
    const time = fields.find(([name]) => name === "t")?.[1] ?? "";
    const age = this.#services.clock.now().getTime() / 1000 - Number(time);
    if (!/^\d+$/.test(time) || Math.abs(age) > tolerance) {
      throw invalid();
    }
    const body = await this.#read(request);
    const signed = new Blob([`${time}.`, body]);
    const algorithm = { name: "HMAC", hash: "SHA-256" };
    const secret = new TextEncoder().encode(this.#key.reveal());
    const key = await crypto.subtle.importKey("raw", secret, algorithm, false, ["sign"]);
    const data = await signed.arrayBuffer();
    const expected = new Uint8Array(await crypto.subtle.sign("HMAC", key, data));
    let match = false;
    for (const [name, value] of fields) {
      const signature = name === "v1" ? fromHex(value ?? "") : undefined;
      match ||= signature !== undefined && equals(signature, expected);
    }
    if (!match) {
      throw invalid();
    }
    const replay = this.#replay;
    if (
      replay !== undefined &&
      !(await replay.first("webhook", await digest(data), tolerance * 2 + 1))
    ) {
      throw invalid();
    }
    return this.#decrypt(body);
  }

  async #read(request: Request): Promise<Uint8Array<ArrayBuffer>> {
    const limit = this.#options.bodyLimit ?? 1024 * 1024;
    const chunks: Uint8Array<ArrayBuffer>[] = [];
    let size = 0;
    for await (const chunk of request.body ?? []) {
      size += chunk.byteLength;
      if (size > limit) {
        throw new ZitadelAuthError("webhook_invalid", {});
      }
      chunks.push(chunk as Uint8Array<ArrayBuffer>);
    }
    return new Uint8Array(await new Blob(chunks).arrayBuffer());
  }

  async #decrypt(body: Uint8Array): Promise<Uint8Array> {
    const text = new TextDecoder().decode(body);
    const { decrypter, keys } = this.#options;
    if (!/^[\w-]+(\.[\w-]*){4}$/.test(text)) {
      // Whoever sends to an encrypted target encrypts.
      if (decrypter !== undefined) {
        throw new ZitadelAuthError("webhook_invalid", {});
      }
      try {
        JSON.parse(text);
      } catch {
        throw new ZitadelAuthError("webhook_invalid", {});
      }
      return body;
    }
    if (decrypter === undefined || keys === undefined) {
      throw new ZitadelAuthError("webhook_invalid", {});
    }
    try {
      const inner = await decrypter.decrypt(text);
      const claims = await new ZitadelJwt({ clock: this.#services.clock }).verify(inner, keys, {
        requireExpiry: false,
      });
      return new TextEncoder().encode(JSON.stringify(claims));
    } catch (cause) {
      // Keys that cannot be read now are not the fault of the caller.
      if (ZitadelAuthError.is(cause) && cause.temporary) {
        throw cause;
      }
      throw new ZitadelAuthError("webhook_invalid", {}, { cause });
    }
  }
}

// The signed data, not the header: a caller can add text to the header.
async function digest(data: BufferSource): Promise<string> {
  return base64Url(new Uint8Array(await crypto.subtle.digest("SHA-256", data)));
}
