import { type ZitadelResourceOptions, userStore } from "@zitadel/sdk-core/session";
import { bindResource } from "./bind-resource.js";
import type { ZitadelUserResult } from "./types.js";

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It shares the session read of the same options, so a page that uses both with the same options
 * causes one request. Handles are keyed on the options as passed, and the project is read per
 * request. It has the same status rules: `loading` means unknown, `error` means no answer, and
 * neither means signed out. It has the same lifetime too: the answer is kept for one second after
 * the final leave, and a mounted hook reads again only on refresh, so a change of the
 * configuration does not restart it.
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
 *   readonly user = injectUser({ projectId: "296547382910273" });
 * }
 * ```
 *
 * @param options - Which project to read, as {@link injectSession} takes them.
 * @returns The user snapshot and {@link ZitadelUserResult | refresh}, in the form the framework
 *   reads.
 * @see {@link injectSession}
 */
export function injectUser(options: ZitadelResourceOptions = {}): ZitadelUserResult {
  return bindResource("injectUser", userStore, options);
}
