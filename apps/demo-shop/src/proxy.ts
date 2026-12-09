import { zitadelMiddleware } from "@zitadel/sdk-next/middleware";
import type { NextRequest } from "next/server";

import { config as shop } from "./config";

/**
 * Forwards `/__nextgen/*` to the Zitadel server, so the project's issuer, its
 * token endpoint and the sign-in widget's flow API all live on Shop's origin.
 * Shop's pages are guarded by its own code-flow session, not by the widget's
 * session (contracts, section 2), so no route is listed as protected here.
 */
export function proxy(req: NextRequest) {
  return zitadelMiddleware(req, {
    url: shop.zitadelUrl,
    projectId: shop.projectId,
    protectedRoutes: [],
    loginPath: "/login",
  });
}

export const config = {
  matcher: ["/__nextgen/:path*", "/.well-known/oauth-authorization-server/:path*"],
};
