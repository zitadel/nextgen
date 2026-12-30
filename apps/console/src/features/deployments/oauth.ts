import { api } from "@/api/zitadel";
import type { Deployment } from "@/features/deployments/deployment";
import type { ReleasePointer, ResolvedPointer } from "@/features/deployments/release";
import { getPlatformProjectId, isOAuthServerEnabled } from "@/runtime/runtime";

/**
 * Whether a release turns the project's OAuth authorization server on, and
 * where its issuers are.
 *
 * The setting is the `oauth` pointer a release pins (`enabled` on the
 * revision `GET /oauth_settings/{id}` serves). A release without one leaves
 * the server off. Deploying or rolling back applies the release's setting, so
 * the console only reads it. The platform project's server is on whenever the
 * runtime has one, whatever its releases pin.
 *
 * The server answers as an issuer on a primary origin only while it runs the
 * OAuth authorization server at all (`oauth.enabled`, which the runtime
 * document carries), the live primary deployment serves that origin, and its
 * release has OAuth on (`internal/oauth/settings.go`).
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

function platformOAuth(): OAuthState {
  return isOAuthServerEnabled() ? "on" : "off";
}

/** The OAuth state the pointers pin. */
async function pointersOAuth(
  projectId: string,
  pointers: readonly ReleasePointer[],
): Promise<OAuthState> {
  if (projectId === getPlatformProjectId()) return platformOAuth();
  const pointer = pointers.find((candidate) => candidate.kind === "oauth");
  if (pointer === undefined) return "off";
  try {
    const body = await api.getOAuthSettings(projectId, pointer.revision_id);
    return body.oauth.enabled ? "on" : "off";
  } catch {
    return "unknown";
  }
}

/** The OAuth state of pointers already resolved, as the release detail holds them. */
export function pointersOAuthState(
  projectId: string,
  pointers: readonly ResolvedPointer[],
): OAuthState {
  if (projectId === getPlatformProjectId()) return platformOAuth();
  const pointer = pointers.find((candidate) => candidate.kind === "oauth");
  if (pointer === undefined) return "off";
  const document = pointer.document as { enabled?: unknown } | undefined;
  if (typeof document?.enabled !== "boolean") return "unknown";
  return document.enabled ? "on" : "off";
}

/** The OAuth state of the release, read by id. */
export async function releaseOAuth(projectId: string, releaseId: string): Promise<OAuthState> {
  try {
    const release = await api.getRelease(projectId, releaseId);
    return await pointersOAuth(projectId, release.pointers);
  } catch {
    return "unknown";
  }
}

/**
 * The OAuth state of a deployment's release. Every deployment read asks for
 * its release embedded; one without it reads as unknown.
 */
export async function deploymentOAuth(deployment: Deployment): Promise<OAuthState> {
  return deployment.release
    ? pointersOAuth(deployment.project_id, deployment.release.pointers)
    : "unknown";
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

/** Origins and the OAuth state of the release they serve. */
export interface ServedIssuers {
  oauth: OAuthState;
  origins: string[];
}

/**
 * The origins a deployment serves, with its release's OAuth state. A state
 * still being read counts as unknown, which loses nothing until it is known.
 */
export function servedIssuers(deployment: Deployment, oauth: OAuthState | undefined): ServedIssuers;
export function servedIssuers(
  deployment: Deployment | undefined,
  oauth: OAuthState | undefined,
): ServedIssuers | undefined;
export function servedIssuers(
  deployment: Deployment | undefined,
  oauth: OAuthState | undefined,
): ServedIssuers | undefined {
  if (deployment === undefined) return undefined;
  return { oauth: oauth ?? "unknown", origins: deployment.targets.map((target) => target.origin) };
}

/** An issuer that stops answering, and why. */
export interface LostIssuer {
  origin: string;
  /**
   * `dropped`: the next deployment leaves the origin out, so it refuses every
   * sign-in. `off`: it keeps the origin, and its release has OAuth off.
   */
  reason: "off" | "dropped";
}

/**
 * The origins that are issuers now and will not be after the next
 * deployment. Nothing is lost while OAuth is not known to be on now, or while
 * the server runs without it; when the next state is unknown, nothing is
 * claimed either.
 */
export function lostIssuers(current: ServedIssuers | undefined, next: ServedIssuers): LostIssuer[] {
  if (!isOAuthServerEnabled()) return [];
  if (current === undefined || current.oauth !== "on" || next.oauth === "unknown") return [];
  return current.origins.flatMap((origin): LostIssuer[] => {
    if (!next.origins.includes(origin)) return [{ origin, reason: "dropped" }];
    return next.oauth === "off" ? [{ origin, reason: "off" }] : [];
  });
}

/** What Project Settings shows under a primary origin. */
export type OriginIssuer =
  | { state: "on"; issuer: string; metadata: string }
  | { state: "not_deployed" };

/**
 * What the project's primary origins answer as issuers: the live primary
 * deployment's origins and its release's OAuth state. `undefined` while no
 * primary deployment is live.
 */
export interface ProjectIssuers {
  projectId: string;
  live?: ServedIssuers;
}

export async function readProjectIssuers(
  projectId: string,
  live: Deployment | undefined,
): Promise<ProjectIssuers> {
  return { projectId, live: live && servedIssuers(live, await deploymentOAuth(live)) };
}

/**
 * The issuer a primary origin answers as now, or that nothing is deployed to
 * it. `undefined` for an origin that is served without a known issuer, and
 * for every origin while the server runs without OAuth.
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
