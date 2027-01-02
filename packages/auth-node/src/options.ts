import type { ZitadelAuthorizeStep } from "./authorize/authorize.ts";
import type { ZitadelCredential } from "./credential/credential.ts";
import type { ZitadelDialect, ZitadelTokenVerifier } from "./dialect/dialect.ts";
import type { ZitadelAlgorithm, ZitadelPublicKey, ZitadelSigner } from "./jose/jose.ts";
import type { ZitadelGuard } from "./guard/guard.ts";
import type { ZitadelLoginHook } from "./login/login.ts";
import type { ZitadelLogoutReceiver } from "./logout/logout.ts";
import type { ZitadelServerMetadata } from "./metadata/metadata.ts";
import type { ZitadelDecider } from "./permission/permission.ts";
import type { ZitadelServices } from "./port/port.ts";
import type { ZitadelUserSessionSource } from "./session/session.ts";
import type { ZitadelProofSender } from "./proof/signature.ts";

/**
 * Other implementations of the replaceable parts. Everything is optional.
 */
export interface ZitadelAuthOptions {
  /**
   * The transport of every outgoing call. Default: `undici` with HTTP/2 when it is installed, else `globalThis.fetch`. The MCP
   * client checks a name before it calls your transport, so the transport must
   * check the address that it connects to and follow no redirect.
   */
  readonly fetch?: ZitadelServices["fetch"] | undefined;
  /**
   * The time limit of each call. Default 10 000.
   */
  readonly timeoutMs?: number | undefined;
  readonly clock?: ZitadelServices["clock"] | undefined;
  /**
   * A crypto-safe source of random bytes.
   */
  readonly random?: ZitadelServices["random"] | undefined;
  /**
   * Hands a started renewal to the platform, such as `ctx.waitUntil` on Workers.
   */
  readonly waitUntil?: ZitadelServices["waitUntil"];
  readonly clientAddress?:
    | ((request: Request, ...rest: readonly unknown[]) => string | undefined)
    | undefined;
  readonly cache?: ZitadelServices["cache"] | undefined;
  /**
   * With several servers, a shared locker.
   */
  readonly locker?: ZitadelServices["locker"] | undefined;
  /**
   * Default: the encrypted cookie.
   */
  readonly sessionSource?: ZitadelUserSessionSource | undefined;
  /**
   * Default: from `clientSecret`.
   */
  readonly credential?: ZitadelCredential | undefined;
  readonly algorithms?: readonly ZitadelAlgorithm[] | undefined;
  /**
   * Own steps after those of the library. They cannot replace a security value.
   */
  readonly authorizeSteps?: readonly ZitadelAuthorizeStep[] | undefined;
  /**
   * Adds a proof to each call with a token, such as an HTTP signature.
   */
  readonly proofSender?: ZitadelProofSender | undefined;
  /**
   * Binds the tokens of the application to this ES256 or EdDSA key, with DPoP
   * (RFC 9449). Token, introspection and revocation requests then carry a proof.
   * It cannot go with `proofSender`.
   */
  readonly dpop?: ZitadelSigner | undefined;
  readonly loginHooks?: readonly ZitadelLoginHook[] | undefined;
  /**
   * By the path below the auth routes. Default: back-channel logout, if the store has an index.
   */
  readonly logoutReceivers?: Readonly<Record<string, ZitadelLogoutReceiver>> | undefined;
  readonly tokenVerifier?: ZitadelTokenVerifier | undefined;
  /**
   * Default: roles and scopes.
   */
  readonly decider?: ZitadelDecider | undefined;
  readonly defaultGuard?: ZitadelGuard | undefined;
  /**
   * Default: Nextgen, the next generation of Zitadel. Pass `ZitadelV4Dialect` to read Zitadel v4.
   */
  readonly dialect?: ZitadelDialect | undefined;
  /**
   * The `acr` values that count as a second factor. Default `["mfa"]`.
   */
  readonly mfaAcrValues?: readonly string[] | undefined;
  /**
   * With it, discovery is never read.
   */
  readonly serverMetadata?: ZitadelServerMetadata | undefined;
  /**
   * With them, the keys are never read.
   */
  readonly signingKeys?: readonly ZitadelPublicKey[] | undefined;
  /**
   * Host names with a private address that the MCP client may call, for development.
   */
  readonly allowedPrivateHosts?: readonly string[] | undefined;
}
