import { cookies } from "next/headers";
import { NextResponse } from "next/server";

import { config } from "@/config";
import { ACCOUNT_COOKIE, ACCOUNT_TTL_SECONDS, sealAccount, sessionSecret } from "@/lib/account";
import { checkPassword } from "@/lib/users";

const safeReturn = (value: FormDataEntryValue | null): string =>
  typeof value === "string" && value.startsWith("/") && !value.startsWith("//") ? value : "/orders";

/**
 * Shop's own sign-in, from before Zitadel: an email and a password checked
 * against Shop's users table. It sets Shop's own session cookie, which the
 * sign-in proxy reads to vouch for the user (on-ramp.md §2).
 */
export async function POST(request: Request) {
  const form = await request.formData();
  const returnTo = safeReturn(form.get("return_to"));
  const user = await checkPassword(
    String(form.get("email") ?? ""),
    String(form.get("password") ?? ""),
  );
  if (user === undefined) {
    const back = new URL(`${config.shopUrl}/`);
    back.searchParams.set("error", "wrong_password");
    if (returnTo !== "/orders") {
      back.searchParams.set("return_to", returnTo);
    }
    return NextResponse.redirect(back, { status: 303 });
  }
  (await cookies()).set(ACCOUNT_COOKIE, await sealAccount(user.id, sessionSecret()), {
    httpOnly: true,
    sameSite: "lax",
    secure: config.shopUrl.startsWith("https://"),
    path: "/",
    maxAge: ACCOUNT_TTL_SECONDS,
  });
  return NextResponse.redirect(`${config.shopUrl}${returnTo}`, { status: 303 });
}
