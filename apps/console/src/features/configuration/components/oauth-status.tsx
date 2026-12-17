import { Loader2 } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { OAUTH_LABEL, type OAuthState } from "@/features/deployments/oauth";
import { isOAuthServerEnabled } from "@/runtime/runtime";

/** What a release's OAuth authorization server is called on every screen. */
export const OAUTH_SERVER = "OAuth authorization server";

/**
 * A release's OAuth setting on a page. No status dot: it is what the release
 * configures, which says nothing about whether an issuer answers.
 */
export function OAuthStatusBadge({ state }: { state: OAuthState }) {
  return <Badge variant="secondary">{OAUTH_LABEL[state]}</Badge>;
}

/**
 * A release's OAuth setting in a drawer, `undefined` while it is checked.
 * Plain text: inside a form a pill competes with the choices. A release with
 * OAuth enabled says when the server runs without it, since the setting takes
 * effect only once the server turns it on.
 */
export function OAuthStatusRow({ state }: { state: OAuthState | undefined }) {
  return (
    <div role="status" className="flex flex-col gap-1 text-xs leading-4 text-muted-foreground">
      <div className="flex h-6 items-center justify-between gap-2">
        <span>{OAUTH_SERVER}</span>
        {state === undefined ? (
          <span className="flex items-center gap-2">
            <Loader2 className="size-4 animate-spin text-foreground" aria-hidden />
            Checking status…
          </span>
        ) : (
          <span className="text-foreground">{OAUTH_LABEL[state]}</span>
        )}
      </div>
      {state === "on" && !isOAuthServerEnabled() && (
        <p>
          OAuth is disabled on this server. The release setting will take effect when OAuth is
          enabled on the server.
        </p>
      )}
    </div>
  );
}
