import { bindResource } from "./bind-resource.js";
import type { ZitadelSessionResult } from "./types.js";

/**
 * Reads whether a user is signed in, and who, for an app's own UI. The store reads the project that
 * `provideZitadel()` or `configureZitadel()` set up, so the function takes no options.
 *
 * In a service or a resolver, inject {@link ZitadelSessionService}, which has the same fields and
 * `settled()`. To protect a route, use the guards of `@zitadel/sdk-angular/router`. Called in an
 * environment injection context anyway, such as a guard, every call returns the application's one
 * shared binding, so calls do not add up.
 *
 * @example
 * ```ts
 * import { Component } from "@angular/core";
 * import { injectSession } from "@zitadel/sdk-angular";
 *
 * @Component({
 *   selector: "app-account-menu",
 *   template: `@switch (session.status()) {
 *     @case ("error") {
 *       <span role="alert">Session unavailable</span>
 *     }
 *     @case ("authenticated") {
 *       <a href="/profile">{{ session.session()?.display ?? session.session()?.identifier }}</a>
 *     }
 *     @case ("unauthenticated") {
 *       <a href="/login">Sign in</a>
 *     }
 *   }`,
 * })
 * export class AccountMenu {
 *   readonly session = injectSession();
 * }
 * ```
 *
 * @returns The session's signals, and `refresh`.
 */
export function injectSession(): ZitadelSessionResult {
  return bindResource("injectSession", "session");
}
