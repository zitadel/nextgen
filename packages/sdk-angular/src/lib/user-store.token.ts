import { inject, InjectionToken } from "@angular/core";
import {
  createUserStore,
  sessionStore,
  userStore,
  type ZitadelUserStore,
} from "@zitadel/sdk-core/session";

import { ZITADEL_SESSION_STORE } from "./session-store.token.js";

/**
 * The user store that the Angular SDK reads: the user view of {@link ZITADEL_SESSION_STORE}.
 *
 * It is not exported from the package. An application provides the session store, and the user
 * follows. For the page's session store it is the page's own user store, so `userStore()` and
 * `injectUser()` keep sharing one binding.
 */
export const USER_STORE = new InjectionToken<ZitadelUserStore>("USER_STORE", {
  providedIn: "root",
  factory: () => {
    const session = inject(ZITADEL_SESSION_STORE);
    if (session === sessionStore()) {
      return userStore();
    }
    return createUserStore(session);
  },
});
