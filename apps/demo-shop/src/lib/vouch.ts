import { ACCOUNT_COOKIE, cookieValue, openAccount, sessionSecret } from "./account";
import { getUser } from "./users";

/** The user the proxy vouches for, as the SDK's `vouch` option takes it. */
export interface VouchedShopper {
  readonly id: string;
  readonly email: string;
  readonly name: string;
}

/**
 * Who is signed in to Shop with Shop's own password, for the proxy to vouch
 * for (on-ramp.md §2): read from the `shop_account` cookie of the browser's
 * request, so Zitadel signs the same person in without asking again. Shop's
 * id becomes the user's `app:shop` link and the tokens' `app_sub`.
 */
export async function shopVouch(
  request: Request,
  secret = sessionSecret(),
): Promise<VouchedShopper | null> {
  const account = await openAccount(
    cookieValue(request.headers.get("cookie"), ACCOUNT_COOKIE),
    secret,
  );
  const user = account ? getUser(account.userId) : undefined;
  return user ? { id: user.id, email: user.email, name: user.name } : null;
}
