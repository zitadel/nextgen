import { cookies } from "next/headers";
import { NextResponse } from "next/server";

import { config } from "@/config";
import { ACCOUNT_COOKIE } from "@/lib/account";
import { dropSession, SESSION_COOKIE } from "@/lib/session";

/** Sign out of Shop, both ways: the Zitadel code-flow session and Shop's own. */
export async function POST() {
  const jar = await cookies();
  dropSession(jar.get(SESSION_COOKIE)?.value);
  jar.delete(SESSION_COOKIE);
  jar.delete(ACCOUNT_COOKIE);
  return NextResponse.redirect(`${config.shopUrl}/`, { status: 303 });
}
