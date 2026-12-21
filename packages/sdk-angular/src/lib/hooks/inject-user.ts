import { bindResource } from "./bind-resource.js";
import type { ZitadelUserResult } from "./types.js";

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It is the same read as {@link injectSession}: a page that uses both makes one request. It has the
 * same status rules: `loading` means unknown, `error` means no answer, and neither means signed out.
 * It reads the project that `provideZitadel()` or `configureZitadel()` set up, so the function takes
 * no options. In a service or a resolver, inject {@link ZitadelUserService} instead.
 *
 * @example
 * ```ts
 * import { Component } from "@angular/core";
 * import { injectUser } from "@zitadel/sdk-angular";
 *
 * @Component({
 *   selector: "app-greeting",
 *   template: `@if (user.status() === "authenticated") {
 *     <p>Hello, {{ user.user()?.display ?? user.user()?.identifier }}</p>
 *   }`,
 * })
 * export class Greeting {
 *   readonly user = injectUser();
 * }
 * ```
 *
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link injectSession}
 */
export function injectUser(): ZitadelUserResult {
  return bindResource("injectUser", "user");
}
