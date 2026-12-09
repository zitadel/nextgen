import { cookies } from "next/headers";
import { NextResponse } from "next/server";

import { config } from "@/config";
import { authorizeUrl, pkce, randomToken } from "@/lib/oauth";
import { putPending, SIGNIN_COOKIE } from "@/lib/session";

/** The scopes Shop's web app asks for: its own two, which the support agent may later act with. */
export const WEB_SCOPE = "openid orders.read refunds.write";

const safeReturn = (value: string | null): string =>
  value?.startsWith("/") && !value.startsWith("//") ? value : "/orders";

/**
 * Start the code flow with the `web` client. The issuer sends the browser to
 * Shop's own `/login`, where the sdk-next widget signs the user in, then back
 * to `/callback`.
 */
export async function GET(request: Request) {
  const state = randomToken(16);
  const { verifier, challenge } = await pkce();
  putPending(state, {
    verifier,
    returnTo: safeReturn(new URL(request.url).searchParams.get("return_to")),
  });
  (await cookies()).set(SIGNIN_COOKIE, state, {
    httpOnly: true,
    sameSite: "lax",
    path: "/callback",
    maxAge: 600,
  });
  return NextResponse.redirect(
    authorizeUrl({
      issuer: config.issuer,
      clientId: config.web.clientId,
      redirectUri: `${config.shopUrl}/callback`,
      resource: config.resource,
      scope: WEB_SCOPE,
      state,
      challenge,
    }),
  );
}
