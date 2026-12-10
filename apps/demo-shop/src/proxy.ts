import { zitadelMiddleware } from "@zitadel/sdk-next/middleware";
import type { NextRequest } from "next/server";

import { config as shop } from "./config";
import { shopVouch } from "./lib/vouch";

/**
 * Forwards `/__nextgen/*` to the Zitadel server, so the project's issuer, its
 * token endpoint and the sign-in widget's flow API all live on Shop's origin.
 * Shop's pages are guarded by its own code-flow session, not by the widget's
 * session (contracts, section 2), so no route is listed as protected here.
 *
 * When someone signed in with Shop's own password starts a Zitadel sign-in,
 * the proxy vouches for them with Shop's `web` client (on-ramp.md §2), which
 * the login config names in `vouch.clients`: Zitadel signs them in without a
 * second password, linked to Shop's id.
 */
export function proxy(req: NextRequest) {
  return zitadelMiddleware(req, {
    url: shop.zitadelUrl,
    projectId: shop.projectId,
    protectedRoutes: [],
    loginPath: "/login",
    vouch: shopVouch,
    clientId: shop.web.clientId || undefined,
    clientSecret: shop.web.clientSecret || undefined,
  });
}

export const config = {
  matcher: ["/__nextgen/:path*", "/.well-known/oauth-authorization-server/:path*"],
};
