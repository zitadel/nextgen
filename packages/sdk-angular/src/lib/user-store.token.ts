import { inject } from "@angular/core";
import { userStoreOf, type ZitadelUserStore } from "@zitadel/sdk-core/session";

import { ZITADEL_SESSION_STORE } from "./session-store.token.js";

/**
 * The user store that the Angular SDK reads: the user view of {@link ZITADEL_SESSION_STORE} as the
 * calling injection context resolves it, so `injectUser()` and `injectSession()` read the same store
 * wherever the token is provided. The page's session store has the page's user store; the view of
 * a provided store belongs to the application that provided it.
 *
 * @returns The user store of the injected session store.
 */
export function injectUserStore(): ZitadelUserStore {
  return userStoreOf(inject(ZITADEL_SESSION_STORE));
}
