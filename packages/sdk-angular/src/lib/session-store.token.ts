import { InjectionToken } from "@angular/core";
import { sessionStore, type ZitadelSessionStore } from "@zitadel/sdk-core/session";

/**
 * The session store that the Angular SDK reads.
 *
 * {@link ZitadelSessionService}, {@link ZitadelUserService}, {@link injectSession},
 * {@link injectUser} and the guards of `@zitadel/sdk-angular/router` all take the store from this
 * token. Without a provider it is the page's store, the one `sessionStore()` returns, so an
 * application registers nothing.
 *
 * Provide it to put another store behind all of them at once, for example in a test or a Storybook
 * story. Provide it in the application's providers, because the services and the guards are
 * resolved from the root injector. The `<zitadel-auth-*>` widgets and the `injectMy*` functions do not
 * read it.
 *
 * @example
 * ```ts
 * import type { ApplicationConfig } from "@angular/core";
 * import { ZITADEL_SESSION_STORE } from "@zitadel/sdk-angular";
 *
 * export const appConfig: ApplicationConfig = {
 *   providers: [{ provide: ZITADEL_SESSION_STORE, useFactory: createMyStore }],
 * };
 * ```
 */
export const ZITADEL_SESSION_STORE = new InjectionToken<ZitadelSessionStore>(
  "ZITADEL_SESSION_STORE",
  {
    providedIn: "root",
    factory: sessionStore,
  },
);
