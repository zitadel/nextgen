import { cookies } from "next/headers";

import { readSession, SESSION_COOKIE, type WebSession } from "./session";

/** The signed-in user of this request, from Shop's own session cookie. */
export async function currentSession(): Promise<WebSession | undefined> {
  return readSession((await cookies()).get(SESSION_COOKIE)?.value);
}
