import { cookies } from "next/headers";
import { NextResponse } from "next/server";

import { config } from "@/config";
import { randomToken, redeemCode } from "@/lib/oauth";
import { shopperId } from "@/lib/shopper";
import { putSession, SESSION_COOKIE, SIGNIN_COOKIE, takePending } from "@/lib/session";
import { zitadel } from "@/lib/zitadel";

/** Finish the code flow: redeem the code, verify the token, keep it on the server. */
export async function GET(request: Request) {
  const url = new URL(request.url);
  const jar = await cookies();
  const state = url.searchParams.get("state") ?? "";
  const code = url.searchParams.get("code");
  const pending =
    state !== "" && jar.get(SIGNIN_COOKIE)?.value === state ? takePending(state) : undefined;
  jar.delete(SIGNIN_COOKIE);
  if (pending === undefined || code === null) {
    const reason = url.searchParams.get("error") ?? "invalid_state";
    return NextResponse.redirect(`${config.shopUrl}/?error=${encodeURIComponent(reason)}`);
  }
  const tokens = await redeemCode(
    config.issuer,
    config.web,
    code,
    pending.verifier,
    `${config.shopUrl}/callback`,
    config.resource,
  );
  const caller = await zitadel.verify(
    new Request(config.resource, { headers: { authorization: `Bearer ${tokens.access_token}` } }),
  );
  const id = randomToken(32);
  const expiresAt = Date.now() + (tokens.expires_in ?? 300) * 1000;
  putSession(id, { userId: shopperId(caller), accessToken: tokens.access_token, expiresAt });
  jar.set(SESSION_COOKIE, id, {
    httpOnly: true,
    sameSite: "lax",
    path: "/",
    expires: new Date(expiresAt),
  });
  return NextResponse.redirect(`${config.shopUrl}${pending.returnTo}`);
}
