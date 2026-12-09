import { cookies } from "next/headers";
import { NextResponse } from "next/server";

import { config } from "@/config";
import { dropSession, SESSION_COOKIE } from "@/lib/session";

export async function POST() {
  const jar = await cookies();
  dropSession(jar.get(SESSION_COOKIE)?.value);
  jar.delete(SESSION_COOKIE);
  return NextResponse.redirect(`${config.shopUrl}/`, { status: 303 });
}
