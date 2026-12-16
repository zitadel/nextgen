import { inject, InjectionToken } from "@angular/core";
import {
  createUserStore,
  sessionStore,
  userStore,
  type ZitadelSessionStore,
  type ZitadelUserStore,
} from "@zitadel/sdk-core/session";

import { ZITADEL_SESSION_STORE } from "./session-store.token.js";

/**
 * Returns the user view of a session store, the same object for the same store.
 */
const USER_STORES = new InjectionToken<(session: ZitadelSessionStore) => ZitadelUserStore>(
  "USER_STORES",
  {
    providedIn: "root",
    factory: () => {
      const views = new WeakMap<ZitadelSessionStore, ZitadelUserStore>();
      return (session) => {
        if (session === sessionStore()) {
          return userStore();
        }
        const view = views.get(session) ?? createUserStore(session);
        views.set(session, view);
        return view;
      };
    },
  },
);

/**
 * The user store that the Angular SDK reads: the user view of {@link ZITADEL_SESSION_STORE} as the
 * calling injection context resolves it, so `injectUser()` and `injectSession()` read the same store
 * wherever the token is provided. The views belong to the application, so two applications on one
 * page, or two server requests, share none.
 *
 * @returns The user store of the injected session store.
 */
export function injectUserStore(): ZitadelUserStore {
  return inject(USER_STORES)(inject(ZITADEL_SESSION_STORE));
}
