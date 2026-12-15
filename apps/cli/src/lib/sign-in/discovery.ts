import { apiBaseUrl } from "@zitadel/api/runtime/base-url";

import { SignInError } from "./errors";
import { signInRequest } from "./http";

/** Where the platform issuer serves the CLI's client document, under the issuer. */
const CLI_CLIENT_DOCUMENT_PATH = "/cli-client.json";

/**
 * The CLI's client ID at `issuer`: the URL of its client ID metadata document
 * (ADR 082 §9), which the platform issuer serves and answers itself, so every
 * server knows the CLI with no outside host (ADR 095 §5). The document names
 * the loopback redirect and asks for no secret.
 *
 * @param issuer - The platform issuer.
 * @returns The client ID.
 */
export function cliClientId(issuer: string): string {
  return `${issuer.replace(/\/+$/, "")}${CLI_CLIENT_DOCUMENT_PATH}`;
}

/** What a server's discovery documents say about signing a person in. */
export type ServerAuthorization = Readonly<{
  /** The API's identifier: the `resource` asked for, and the token's `aud`. */
  resource: string;
  issuer: string;
  authorizationEndpoint: string;
  tokenEndpoint: string;
  revocationEndpoint?: string;
  /** The scopes a token issued for a person can be used with. */
  scopes: readonly string[];
  /**
   * The metadata promises `iss` on every authorization response
   * (`authorization_response_iss_parameter_supported`, RFC 9207), so one
   * without it is refused.
   */
  issParameterSupported: boolean;
}>;

/**
 * Finds where to sign in to `server`, the way an MCP client finds it: the MCP
 * endpoint's protected-resource metadata (RFC 9728) names the platform
 * issuer and the scopes a person's token can use, and the issuer's metadata
 * (RFC 8414) names its endpoints. The token is asked for the API itself, which
 * that issuer also signs for.
 *
 * @param server - The server's URL.
 * @param signal - The run's signal.
 * @returns Where and how to sign in.
 * @throws {SignInError} When the server signs no person in, or answers with nothing usable.
 */
export async function discoverAuthorization(
  server: string,
  signal: AbortSignal,
): Promise<ServerAuthorization> {
  const api = apiBaseUrl(server);
  const endpoint = await getJson(wellKnownUrl("oauth-protected-resource", `${api}/mcp`), signal);
  const issuer = Array.isArray(endpoint?.authorization_servers)
    ? endpoint.authorization_servers[0]
    : undefined;
  if (typeof issuer !== "string") {
    throw new SignInError(`${server} does not sign people in with OAuth`, {
      code: "E_NOT_IMPLEMENTED",
      reason: "sign-in-oauth-unsupported",
    });
  }
  const metadata = await getJson(wellKnownUrl("oauth-authorization-server", issuer), signal);
  if (
    metadata?.issuer !== issuer ||
    typeof metadata.authorization_endpoint !== "string" ||
    typeof metadata.token_endpoint !== "string"
  ) {
    throw new SignInError(`${issuer} publishes no usable sign-in metadata`, {
      code: "E_VALIDATION",
      reason: "sign-in-metadata-unusable",
    });
  }
  const methods = metadata.code_challenge_methods_supported;
  if (!Array.isArray(methods) || !methods.includes("S256")) {
    throw new SignInError(`${issuer} does not support PKCE with S256`, {
      code: "E_VALIDATION",
      reason: "sign-in-no-pkce",
    });
  }
  const scopes = Array.isArray(endpoint.scopes_supported)
    ? endpoint.scopes_supported.filter((scope: unknown): scope is string => {
        return typeof scope === "string";
      })
    : [];
  return {
    resource: api,
    issuer,
    authorizationEndpoint: metadata.authorization_endpoint,
    tokenEndpoint: metadata.token_endpoint,
    ...(typeof metadata.revocation_endpoint === "string"
      ? { revocationEndpoint: metadata.revocation_endpoint }
      : {}),
    scopes,
    issParameterSupported: metadata.authorization_response_iss_parameter_supported === true,
  };
}

/**
 * RFC 8414 §3.1 and RFC 9728 §3.1: the well-known segment goes between the
 * identifier's host and its path,
 * `https://h/.well-known/oauth-authorization-server/oauth`.
 *
 * @param name - The well-known name.
 * @param identifier - The issuer or resource.
 * @returns The metadata's URL.
 */
function wellKnownUrl(name: string, identifier: string): string {
  const url = new URL(identifier);
  const path = url.pathname === "/" ? "" : url.pathname.replace(/\/$/, "");
  return `${url.origin}/.well-known/${name}${path}`;
}

/**
 * Reads a discovery document: undefined for a 404 or a body that is no JSON.
 *
 * @param url - The document's URL.
 * @param signal - The run's signal.
 * @returns The document, untyped: each caller checks the fields it reads.
 */
// biome-ignore lint/suspicious/noExplicitAny: discovery documents are untyped JSON, checked field by field.
async function getJson(url: string, signal: AbortSignal): Promise<any> {
  const response = await signInRequest(url, { headers: { Accept: "application/json" } }, signal);
  if (response.status === 404) {
    return undefined;
  }
  if (!response.ok) {
    throw new SignInError(`${url} answered ${response.status}`, {
      code: "E_NETWORK",
      reason: "sign-in-discovery-failed",
    });
  }
  return response.json().catch(() => {
    return undefined;
  });
}
