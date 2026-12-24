import { randomUUID } from "node:crypto";

import type {
  DpopSession,
  OAuthClientMetadata,
  OAuthClientProvider,
  OAuthDiscoveryState,
  StoredOAuthClientInformation,
  StoredOAuthTokens,
} from "@modelcontextprotocol/client";

import { clientId, redirectUri } from "./clients";

/**
 * The sign-in an MCP host keeps for one server, in memory: the storage the
 * MCP SDK asks its host for. The SDK does the rest.
 */
export class McpSignIn implements OAuthClientProvider {
  readonly redirectUrl = redirectUri;
  readonly clientMetadataUrl = clientId("mcp-client");
  readonly clientMetadata: OAuthClientMetadata = {
    client_name: "mcp-client",
    redirect_uris: [redirectUri],
    // The SDK asks for a refresh token only when its host says it uses one.
    grant_types: ["authorization_code", "refresh_token"],
  };

  private readonly key: DpopSession | undefined;
  private authorizationUrl: URL | undefined;
  private client: StoredOAuthClientInformation | undefined;
  private stored: StoredOAuthTokens | undefined;
  private verifier = "";
  private discovery: OAuthDiscoveryState | undefined;

  /** With a DPoP key, the SDK asks for tokens bound to it; without one, for bearer tokens. */
  constructor(key?: DpopSession) {
    this.key = key;
  }

  dpop(): DpopSession | undefined {
    return this.key;
  }

  /** Optional to the SDK; the server refuses an authorization request without it. */
  state(): string {
    return randomUUID();
  }

  redirectToAuthorization(url: URL): void {
    this.authorizationUrl = url;
  }

  /** Where the SDK last sent the person to sign in. */
  sentTo(): URL {
    if (!this.authorizationUrl) {
      throw new Error("the SDK has not sent the person to sign in");
    }
    return this.authorizationUrl;
  }

  clientInformation(): StoredOAuthClientInformation | undefined {
    return this.client;
  }

  saveClientInformation(client: StoredOAuthClientInformation): void {
    this.client = client;
  }

  tokens(): StoredOAuthTokens | undefined {
    return this.stored;
  }

  saveTokens(tokens: StoredOAuthTokens): void {
    this.stored = tokens;
  }

  codeVerifier(): string {
    return this.verifier;
  }

  saveCodeVerifier(verifier: string): void {
    this.verifier = verifier;
  }

  discoveryState(): OAuthDiscoveryState | undefined {
    return this.discovery;
  }

  saveDiscoveryState(state: OAuthDiscoveryState): void {
    this.discovery = state;
  }

  invalidateCredentials(scope: "all" | "client" | "tokens" | "verifier" | "discovery"): void {
    if (scope === "all" || scope === "client") this.client = undefined;
    if (scope === "all" || scope === "tokens") this.stored = undefined;
    if (scope === "all" || scope === "verifier") this.verifier = "";
    if (scope === "all" || scope === "discovery") this.discovery = undefined;
  }
}
