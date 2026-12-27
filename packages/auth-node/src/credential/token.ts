import { ZitadelAuthError } from "../failure/failure.ts";

const redacted = "[redacted]";

const inspect = Symbol.for("nodejs.util.inspect.custom");

/**
 * A secret text. Every printing, logging and serialization path shows
 * `[redacted]`. Only {@link ZitadelSecret.reveal} gives the value.
 *
 * @example
 * ```ts
 * const secret = ZitadelSecret.from(process.env.ZITADEL_CLIENT_SECRET ?? "");
 * ```
 */
export class ZitadelSecret {
  readonly #value: string;

  protected constructor(value: string) {
    if (value === "") {
      throw new ZitadelAuthError("config_invalid", { field: "secret" });
    }
    this.#value = value;
    Object.defineProperty(this, inspect, { value: () => redacted });
    Object.freeze(this);
  }

  static from(value: string): ZitadelSecret {
    return new ZitadelSecret(value);
  }

  reveal(): string {
    return this.#value;
  }

  toString(): string {
    return redacted;
  }

  toJSON(): string {
    return redacted;
  }
}

/**
 * An access token, hidden like a {@link ZitadelSecret}.
 *
 * @example
 * ```ts
 * const token = ZitadelAccessToken.from(value);
 * ```
 */
export class ZitadelAccessToken extends ZitadelSecret {
  declare readonly kind: "access_token";

  static override from(value: string): ZitadelAccessToken {
    return new ZitadelAccessToken(value);
  }
}

/**
 * A refresh token, hidden like a {@link ZitadelSecret}.
 *
 * @example
 * ```ts
 * const token = ZitadelRefreshToken.from(value);
 * ```
 */
export class ZitadelRefreshToken extends ZitadelSecret {
  declare readonly use: "refresh_token";

  static override from(value: string): ZitadelRefreshToken {
    return new ZitadelRefreshToken(value);
  }
}

/**
 * An ID token, hidden like a {@link ZitadelSecret}.
 *
 * @example
 * ```ts
 * const token = ZitadelIdToken.from(value);
 * ```
 */
export class ZitadelIdToken extends ZitadelSecret {
  declare readonly purpose: "id_token";

  static override from(value: string): ZitadelIdToken {
    return new ZitadelIdToken(value);
  }
}
