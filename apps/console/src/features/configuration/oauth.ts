import { api } from "@/api/zitadel";
import type { LiveConfiguration } from "@/features/configuration/configuration";
import { getPlatformProjectId, isOAuthServerEnabled } from "@/runtime/runtime";

/**
 * Whether the live configuration turns the project's OAuth authorization
 * server on, and where its issuers are.
 *
 * The setting is the `oauth` resource the configuration serves (`enabled` on
 * the revision `GET /oauth_settings/{id}` serves). A configuration without
 * one leaves the server off. Only an apply (`zitadel deploy`) changes it, so
 * the console only reads it.
 *
 * The server answers as an issuer on a primary origin only while it runs the
 * OAuth authorization server at all (`oauth.enabled`, which the runtime
 * document carries), the live configuration is served on that origin, and it
 * has OAuth on (`internal/oauth/settings.go`).
 */

/** `unknown` when the settings revision could not be read. */
export type OAuthState = "on" | "off" | "unknown";

/** What the screens call each state. */
export const OAUTH_LABEL: Record<OAuthState, string> = {
  on: "Enabled",
  off: "Disabled",
  unknown: "Unknown",
};

/** The path the SDK proxy forwards to the server's OAuth namespace. */
const PROXY_PREFIX = "/__nextgen";

/** The OAuth state the live configuration serves. */
async function configurationOAuth(
  projectId: string,
  configuration: LiveConfiguration,
): Promise<OAuthState> {
  const resource = configuration.resources.find((candidate) => candidate.kind === "oauth");
  if (resource === undefined) return "off";
  try {
    const body = await api.getOAuthSettings(projectId, resource.revision_id);
    return body.oauth.enabled ? "on" : "off";
  } catch {
    return "unknown";
  }
}

/**
 * Whether the project's primary origins are its issuers. The platform
 * project's one issuer is the server's own (`{public_base}/oauth`), so its
 * origins are none.
 */
export function hasOriginIssuers(projectId: string): boolean {
  return projectId !== getPlatformProjectId();
}

/** The issuer a client uses through the app's SDK proxy (ADR 081, amendment 2026-11-25). */
export function issuerUrl(origin: string, projectId: string): string {
  return `${origin}${PROXY_PREFIX}/oauth/${projectId}`;
}

/** The issuer's RFC 8414 metadata: the well-known path inserted before the issuer's path. */
export function metadataUrl(origin: string, projectId: string): string {
  return `${origin}/.well-known/oauth-authorization-server${PROXY_PREFIX}/oauth/${projectId}`;
}

/** The origins the live configuration is served on, and its OAuth state. */
export interface ServedIssuers {
  oauth: OAuthState;
  origins: string[];
}

/** What Project Settings shows under a primary origin. */
export type OriginIssuer =
  | { state: "on"; issuer: string; metadata: string }
  | { state: "not_deployed" };

/**
 * What the project's primary origins answer as issuers: the origins the live
 * configuration is served on and its OAuth state. `undefined` while nothing
 * has been applied to the project.
 */
export interface ProjectIssuers {
  projectId: string;
  live?: ServedIssuers;
}

export async function readProjectIssuers(
  projectId: string,
  live: LiveConfiguration | undefined,
): Promise<ProjectIssuers> {
  if (live === undefined) return { projectId };
  return {
    projectId,
    live: { oauth: await configurationOAuth(projectId, live), origins: live.origins },
  };
}

/**
 * The issuer a primary origin answers as now, or that the live configuration
 * is not served on it yet. `undefined` for an origin that is served without a
 * known issuer, and for every origin while the server runs without OAuth.
 */
export function originIssuer(issuers: ProjectIssuers, origin: string): OriginIssuer | undefined {
  const { live, projectId } = issuers;
  if (!isOAuthServerEnabled()) return undefined;
  if (live === undefined || !live.origins.includes(origin)) return { state: "not_deployed" };
  if (live.oauth !== "on") return undefined;
  return {
    state: "on",
    issuer: issuerUrl(origin, projectId),
    metadata: metadataUrl(origin, projectId),
  };
}
