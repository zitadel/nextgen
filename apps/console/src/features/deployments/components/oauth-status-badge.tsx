import { StatusBadge } from "@/components/status-badge";
import { OAUTH_LABEL, type OAuthState } from "@/features/deployments/oauth";
import { isOAuthServerEnabled } from "@/runtime/runtime";

/**
 * Whether a release's OAuth authorization server is on: `On` with the
 * success dot, `Off` with the neutral one, and `Unknown` with the neutral one
 * when its settings could not be read.
 */
export function OAuthStatusBadge({ state }: { state: OAuthState }) {
  return <StatusBadge status={state} label={OAUTH_LABEL[state]} />;
}

/**
 * A release's OAuth state as a line in a deployment card, `Loading…` while it
 * is read. A release with OAuth on says that the server runs without it, when
 * it does: the setting takes effect only once the server turns it on.
 */
export function OAuthLine({ state }: { state: OAuthState | undefined }) {
  return (
    <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs leading-4 text-muted-foreground">
      <span>OAuth authorization server</span>
      {state === undefined ? <span>Loading…</span> : <OAuthStatusBadge state={state} />}
      {state === "on" && !isOAuthServerEnabled() && <span>(off on this server)</span>}
    </div>
  );
}
