import { Badge } from "@/components/ui/badge";
import { OAUTH_LABEL, type OAuthState } from "@/features/configuration/oauth";

/** What the project's OAuth authorization server is called on every screen. */
export const OAUTH_SERVER = "OAuth authorization server";

/**
 * The live configuration's OAuth setting on a page. No status dot: it is what
 * the configuration sets, which says nothing about whether an issuer answers.
 */
export function OAuthStatusBadge({ state }: { state: OAuthState }) {
  return <Badge variant="secondary">{OAUTH_LABEL[state]}</Badge>;
}
