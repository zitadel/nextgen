import "server-only";

import { cookies, headers } from "next/headers";
import { cache } from "react";

import { callerOf, type Visitor } from "./zitadel";

const name = "shop_session";

/** The person behind this request, asked once per request. */
export const caller = cache(async () => callerOf((await cookies()).get(name)?.value));

export async function keepSession(token: string) {
  (await cookies()).set(name, token, {
    httpOnly: true,
    sameSite: "lax",
    secure: process.env.APP_ORIGIN?.startsWith("https://"),
    path: "/",
  });
}

export async function dropSession() {
  (await cookies()).delete(name);
}

/** The visitor's address, as the proxy in front of the app reports it. */
export async function visitor(): Promise<Visitor> {
  const all = await headers();
  return {
    ip: all.get("x-forwarded-for")?.split(",")[0]?.trim(),
    user_agent: all.get("user-agent") ?? undefined,
  };
}
