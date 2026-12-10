import { cookies } from "next/headers";

import { ACCOUNT_COOKIE, openAccount, sessionSecret } from "./account";
import { readSession, SESSION_COOKIE, type WebSession } from "./session";
import { getUser } from "./users";

/** The signed-in user of this request, from Shop's code-flow session with Zitadel. */
export async function currentSession(): Promise<WebSession | undefined> {
  return readSession((await cookies()).get(SESSION_COOKIE)?.value);
}

/**
 * Whoever is signed in to Shop, either way:
 *
 * - `zitadel`: through Zitadel's code flow; Shop holds the user's access token,
 *   which the support agent exchanges to refund for them.
 * - `shop`: with Shop's own password form, before Zitadel; no token, so the
 *   support agent cannot act for them until they sign in through Zitadel.
 */
export type Shopper =
  | { readonly via: "zitadel"; readonly id: string; readonly session: WebSession }
  | { readonly via: "shop"; readonly id: string; readonly name: string };

export async function currentShopper(): Promise<Shopper | undefined> {
  const session = await currentSession();
  if (session !== undefined) {
    return { via: "zitadel", id: session.userId, session };
  }
  const account = await openAccount((await cookies()).get(ACCOUNT_COOKIE)?.value, sessionSecret());
  const user = account === undefined ? undefined : getUser(account.userId);
  return user === undefined ? undefined : { via: "shop", id: user.id, name: user.name };
}
