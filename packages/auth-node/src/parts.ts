import type { ZitadelAuthConfig } from "./config/config.ts";
import {
  type ZitadelCredential,
  ZitadelPublicCredential,
  ZitadelSecretCredential,
} from "./credential/credential.ts";
import { type ZitadelDialect, ZitadelV4Dialect } from "./dialect/dialect.ts";
import { ZitadelAuthError } from "./failure/failure.ts";
import type { ZitadelAuthOptions } from "./options.ts";
import { createServices, type ZitadelServices } from "./port/port.ts";

/**
 * The replaceable parts after the options, with their defaults.
 */
export interface ZitadelParts {
  readonly services: ZitadelServices;
  readonly dialect: ZitadelDialect;
  /**
   * How the application proves itself to the login server.
   */
  readonly credential: ZitadelCredential;
}

/**
 * Stands in for the client of a server that only checks tokens. A call that
 * needs the client fails with the name of the missing setting.
 */
const noClient: ZitadelCredential = {
  authenticate: () => Promise.reject(new ZitadelAuthError("config_invalid", { field: "clientId" })),
};

/**
 * Fills every part that the options do not replace. It makes no call.
 *
 * @throws ZitadelAuthError `config_invalid` for a client secret next to a credential.
 *
 * @example
 * ```ts
 * const parts = createParts(config, options);
 * ```
 */
export function createParts(config: ZitadelAuthConfig, options: ZitadelAuthOptions): ZitadelParts {
  const { clientSecret } = config;
  // The hosted mode has no client, and never calls with its credential.
  const { clientId } = config;
  if (clientSecret !== undefined && options.credential !== undefined) {
    throw new ZitadelAuthError("config_invalid", { field: "clientSecret, credential" });
  }
  return {
    services: createServices(options),
    dialect: options.dialect ?? new ZitadelV4Dialect(),
    credential:
      options.credential ??
      (clientId === undefined
        ? noClient
        : clientSecret
          ? new ZitadelSecretCredential(clientId, clientSecret)
          : new ZitadelPublicCredential(clientId)),
  };
}
