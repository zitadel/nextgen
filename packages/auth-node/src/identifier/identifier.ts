import { ZitadelAuthError } from "../failure/failure.ts";

declare const audienceBrand: unique symbol;

/**
 * One value that `aud` must contain, compared character for character.
 */
export type ZitadelAudience = string & { readonly [audienceBrand]: true };

/**
 * Makes a {@link ZitadelAudience} from text.
 *
 * @throws ZitadelAuthError `config_invalid` if the text is not a valid value.
 * @example
 * ```ts
 * const value = ZitadelAudience.from("example");
 * ```
 */
export const ZitadelAudience: { readonly from: (value: string) => ZitadelAudience } = Object.freeze(
  {
    from(value: string): ZitadelAudience {
      if (value === "") {
        throw new ZitadelAuthError("config_invalid", { field: "audience" });
      }
      return value as ZitadelAudience;
    },
  },
);

declare const clientIdBrand: unique symbol;

/**
 * One application.
 */
export type ZitadelClientId = string & { readonly [clientIdBrand]: true };

/**
 * Makes a {@link ZitadelClientId} from text.
 *
 * @throws ZitadelAuthError `config_invalid` if the text is not a valid value.
 * @example
 * ```ts
 * const value = ZitadelClientId.from("example");
 * ```
 */
export const ZitadelClientId: { readonly from: (value: string) => ZitadelClientId } = Object.freeze(
  {
    from(value: string): ZitadelClientId {
      if (value === "") {
        throw new ZitadelAuthError("config_invalid", { field: "clientId" });
      }
      return value as ZitadelClientId;
    },
  },
);

declare const idpIdBrand: unique symbol;

/**
 * One identity provider, the hint of a login.
 */
export type ZitadelIdpId = string & { readonly [idpIdBrand]: true };

/**
 * Makes a {@link ZitadelIdpId} from text.
 *
 * @throws ZitadelAuthError `config_invalid` if the text is not a valid value.
 * @example
 * ```ts
 * const value = ZitadelIdpId.from("example");
 * ```
 */
export const ZitadelIdpId: { readonly from: (value: string) => ZitadelIdpId } = Object.freeze({
  from(value: string): ZitadelIdpId {
    if (value === "") {
      throw new ZitadelAuthError("config_invalid", { field: "idpId" });
    }
    return value as ZitadelIdpId;
  },
});

declare const issuerBrand: unique symbol;

const loopback = new Set(["localhost", "127.0.0.1", "[::1]"]);

/**
 * Whether the host name of a URL is the own machine, where development runs on
 * `http`. These three names count and no other.
 * @internal
 */
export function isLoopback(hostname: string): boolean {
  return loopback.has(hostname);
}

/**
 * Whether an address carries a user name or a password, also an empty one.
 */
function hasUserInfo(value: string, url: URL): boolean {
  return url.username !== "" || url.password !== "" || /^[^/]*\/\/[^/?#]*@/.test(value);
}

/**
 * The address of the Zitadel instance.
 * The text stays exactly as written, so no slash is added or removed.
 */
export type ZitadelIssuer = string & { readonly [issuerBrand]: true };

/**
 * Makes a {@link ZitadelIssuer}. Only `https` is accepted, and `http` on a loopback
 * host for tests. A query or a fragment is refused.
 *
 * @throws ZitadelAuthError `config_invalid` if the address is not valid.
 * @example
 * ```ts
 * const value = ZitadelIssuer.from("https://acme.zitadel.cloud");
 * ```
 */
export const ZitadelIssuer: { readonly from: (value: string) => ZitadelIssuer } = Object.freeze({
  from(value: string): ZitadelIssuer {
    const url = URL.canParse(value) ? new URL(value) : undefined;
    const secure =
      url?.protocol === "https:" || (url?.protocol === "http:" && loopback.has(url.hostname));
    if (
      url === undefined ||
      !secure ||
      hasUserInfo(value, url) ||
      value.trim() !== value ||
      value.includes("#") ||
      value.includes("?")
    ) {
      throw new ZitadelAuthError("config_invalid", { field: "issuer" });
    }
    return value as ZitadelIssuer;
  },
});

declare const keyIdBrand: unique symbol;

/**
 * One key.
 */
export type ZitadelKeyId = string & { readonly [keyIdBrand]: true };

/**
 * Makes a {@link ZitadelKeyId} from text.
 *
 * @throws ZitadelAuthError `config_invalid` if the text is not a valid value.
 * @example
 * ```ts
 * const value = ZitadelKeyId.from("example");
 * ```
 */
export const ZitadelKeyId: { readonly from: (value: string) => ZitadelKeyId } = Object.freeze({
  from(value: string): ZitadelKeyId {
    if (value === "") {
      throw new ZitadelAuthError("config_invalid", { field: "keyId" });
    }
    return value as ZitadelKeyId;
  },
});

declare const projectIdBrand: unique symbol;

/**
 * One project.
 */
export type ZitadelProjectId = string & { readonly [projectIdBrand]: true };

/**
 * Makes a {@link ZitadelProjectId} from text.
 *
 * @throws ZitadelAuthError `config_invalid` if the text is not a valid value.
 * @example
 * ```ts
 * const value = ZitadelProjectId.from("example");
 * ```
 */
export const ZitadelProjectId: { readonly from: (value: string) => ZitadelProjectId } =
  Object.freeze({
    from(value: string): ZitadelProjectId {
      if (value === "") {
        throw new ZitadelAuthError("config_invalid", { field: "projectId" });
      }
      return value as ZitadelProjectId;
    },
  });

/**
 * The text of an address without the default port of its scheme, else unchanged.
 */
export function withoutDefaultPort(address: string): string {
  return address.replace(
    /^(https:\/\/[^/?#]*):443(?=[/?#]|$)|^(http:\/\/[^/?#]*):80(?=[/?#]|$)/i,
    "$1$2",
  );
}

declare const resourceUrlBrand: unique symbol;

/**
 * The address of one API, which is also the audience of its tokens.
 * The text stays as written, so no slash is added or removed. Only a default port
 * (`:443` of `https`, `:80` of `http`) is taken out.
 */
export type ZitadelResourceUrl = string & { readonly [resourceUrlBrand]: true };

/**
 * Makes a {@link ZitadelResourceUrl}. Only `https` is accepted, and `http` on a loopback
 * host for tests. A query or a fragment is refused.
 *
 * @throws ZitadelAuthError `config_invalid` if the address is not valid.
 * @example
 * ```ts
 * const value = ZitadelResourceUrl.from("https://acme.zitadel.cloud");
 * ```
 */
export const ZitadelResourceUrl: { readonly from: (value: string) => ZitadelResourceUrl } =
  Object.freeze({
    from(value: string): ZitadelResourceUrl {
      const url = URL.canParse(value) ? new URL(value) : undefined;
      const secure =
        url?.protocol === "https:" || (url?.protocol === "http:" && loopback.has(url.hostname));
      if (
        url === undefined ||
        !secure ||
        hasUserInfo(value, url) ||
        value.trim() !== value ||
        value.includes("#") ||
        value.includes("?")
      ) {
        throw new ZitadelAuthError("config_invalid", { field: "resourceUrl" });
      }
      return withoutDefaultPort(value) as ZitadelResourceUrl;
    },
  });

/**
 * One role.
 * A role and a scope with the same name are different values, so this is a
 * value object and not a string. Compare two with {@link ZitadelRole.equals}.
 *
 * @example
 * ```ts
 * const value = ZitadelRole.from("orders.read");
 * ```
 */
export class ZitadelRole {
  readonly kind: "role" = "role";
  readonly value: string;

  private constructor(value: string) {
    this.value = value;
    Object.freeze(this);
  }

  /**
   * @throws ZitadelAuthError `config_invalid` if the text is not a valid value.
   */
  static from(value: string): ZitadelRole {
    if (value === "") {
      throw new ZitadelAuthError("config_invalid", { field: "role" });
    }
    return new ZitadelRole(value);
  }

  equals(other: ZitadelRole): boolean {
    return other.kind === this.kind && other.value === this.value;
  }

  toString(): string {
    return this.value;
  }

  toJSON(): string {
    return this.value;
  }
}

/**
 * One permission in a token.
 * A role and a scope with the same name are different values, so this is a
 * value object and not a string. Compare two with {@link ZitadelScope.equals}.
 *
 * @example
 * ```ts
 * const value = ZitadelScope.from("orders.read");
 * ```
 */
export class ZitadelScope {
  readonly kind: "scope" = "scope";
  readonly value: string;

  private constructor(value: string) {
    this.value = value;
    Object.freeze(this);
  }

  /**
   * @throws ZitadelAuthError `config_invalid` if the text is not a valid value.
   */
  static from(value: string): ZitadelScope {
    if (value === "" || /\s/.test(value)) {
      throw new ZitadelAuthError("config_invalid", { field: "scope" });
    }
    return new ZitadelScope(value);
  }

  equals(other: ZitadelScope): boolean {
    return other.kind === this.kind && other.value === this.value;
  }

  toString(): string {
    return this.value;
  }

  toJSON(): string {
    return this.value;
  }
}

declare const serverSessionIdBrand: unique symbol;

/**
 * One session at Zitadel.
 */
export type ZitadelServerSessionId = string & { readonly [serverSessionIdBrand]: true };

/**
 * Makes a {@link ZitadelServerSessionId} from text.
 *
 * @throws ZitadelAuthError `config_invalid` if the text is not a valid value.
 * @example
 * ```ts
 * const value = ZitadelServerSessionId.from("example");
 * ```
 */
export const ZitadelServerSessionId: { readonly from: (value: string) => ZitadelServerSessionId } =
  Object.freeze({
    from(value: string): ZitadelServerSessionId {
      if (value === "") {
        throw new ZitadelAuthError("config_invalid", { field: "serverSessionId" });
      }
      return value as ZitadelServerSessionId;
    },
  });

declare const sessionIdBrand: unique symbol;

/**
 * One session of the application.
 */
export type ZitadelSessionId = string & { readonly [sessionIdBrand]: true };

/**
 * Makes a {@link ZitadelSessionId} from text.
 *
 * @throws ZitadelAuthError `config_invalid` if the text is not a valid value.
 * @example
 * ```ts
 * const value = ZitadelSessionId.from("example");
 * ```
 */
export const ZitadelSessionId: { readonly from: (value: string) => ZitadelSessionId } =
  Object.freeze({
    from(value: string): ZitadelSessionId {
      if (value === "") {
        throw new ZitadelAuthError("config_invalid", { field: "sessionId" });
      }
      return value as ZitadelSessionId;
    },
  });

declare const teamIdBrand: unique symbol;

/**
 * One team.
 */
export type ZitadelTeamId = string & { readonly [teamIdBrand]: true };

/**
 * Makes a {@link ZitadelTeamId} from text.
 *
 * @throws ZitadelAuthError `config_invalid` if the text is not a valid value.
 * @example
 * ```ts
 * const value = ZitadelTeamId.from("example");
 * ```
 */
export const ZitadelTeamId: { readonly from: (value: string) => ZitadelTeamId } = Object.freeze({
  from(value: string): ZitadelTeamId {
    if (value === "") {
      throw new ZitadelAuthError("config_invalid", { field: "teamId" });
    }
    return value as ZitadelTeamId;
  },
});

declare const userIdBrand: unique symbol;

/**
 * One user.
 */
export type ZitadelUserId = string & { readonly [userIdBrand]: true };

/**
 * Makes a {@link ZitadelUserId} from text.
 *
 * @throws ZitadelAuthError `config_invalid` if the text is not a valid value.
 * @example
 * ```ts
 * const value = ZitadelUserId.from("example");
 * ```
 */
export const ZitadelUserId: { readonly from: (value: string) => ZitadelUserId } = Object.freeze({
  from(value: string): ZitadelUserId {
    if (value === "") {
      throw new ZitadelAuthError("config_invalid", { field: "userId" });
    }
    return value as ZitadelUserId;
  },
});
