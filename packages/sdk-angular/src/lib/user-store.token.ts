import { inject } from "@angular/core";
import {
  createUserStore,
  sessionStore,
  userStore,
  type ZitadelSessionStore,
  type ZitadelUserStore,
} from "@zitadel/sdk-core/session";

import { ZITADEL_SESSION_STORE } from "./session-store.token.js";

/**
 * The user view of each provided session store, so one session store always has one user store.
 */
const views = new WeakMap<ZitadelSessionStore, ZitadelUserStore>();

/**
 * The user store that the Angular SDK reads: the user view of {@link ZITADEL_SESSION_STORE} as the
 * calling injection context resolves it, so `injectUser()` and `injectSession()` read the same store
 * wherever the token is provided.
 *
 * @returns The page's own user store for the page's session store, and otherwise the one view of
 *   the provided store.
 */
export function injectUserStore(): ZitadelUserStore {
  const session = inject(ZITADEL_SESSION_STORE);
  if (session === sessionStore()) {
    return userStore();
  }
  const view = views.get(session) ?? createUserStore(session);
  views.set(session, view);
  return view;
}
