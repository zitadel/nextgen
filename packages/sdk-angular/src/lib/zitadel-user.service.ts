import { inject, Injectable, type Signal } from "@angular/core";
import type { ZitadelUserSnapshot } from "@zitadel/sdk-core/session";

import { SharedResources } from "./hooks/shared-resources.js";
import { injectUserStore } from "./user-store.token.js";

/**
 * The signed-in user, as an injectable service, for code that needs only who is signed in.
 *
 * It is the user view of {@link ZitadelSessionService}: the same answer from the same request, with
 * `user` in place of `session`, and the same status rules. It is provided in the root injector, so
 * it needs no registration.
 *
 * The name ends in `Service`, a suffix outside the usual ones of this SDK family: it pairs with `ZitadelSessionService`, and
 * Angular's auth libraries name their injectable `<X>Service`.
 *
 * @example
 * ```ts
 * import { Component, inject } from "@angular/core";
 * import { ZitadelUserService } from "@zitadel/sdk-angular";
 *
 * @Component({
 *   selector: "app-greeting",
 *   template: `@if (user.status() === "authenticated") {
 *     <p>Hello, {{ user.user()?.display ?? user.user()?.identifier }}</p>
 *   }`,
 * })
 * export class Greeting {
 *   protected readonly user = inject(ZitadelUserService);
 * }
 * ```
 */
@Injectable({ providedIn: "root" })
export class ZitadelUserService {
  private readonly store = injectUserStore();
  private readonly bound = inject(SharedResources).bind(this.store);

  /**
   * Where the read stands.
   */
  readonly status: Signal<ZitadelUserSnapshot["status"]> = this.bound.status;

  /**
   * The signed-in user, or `null` unless the status is `authenticated`.
   */
  readonly user: Signal<ZitadelUserSnapshot["user"]> = this.bound.user;

  /**
   * Why the latest read failed, or `null` when it succeeded.
   */
  readonly error: Signal<ZitadelUserSnapshot["error"]> = this.bound.error;

  /**
   * Whether a read is running over an earlier answer.
   */
  readonly isRefreshing: Signal<boolean> = this.bound.isRefreshing;

  /**
   * Reads the session again and updates every reader of the session and the user. It never rejects.
   *
   * @returns The user snapshot of the newest read.
   * @example
   * ```ts
   * await inject(ZitadelUserService).refresh();
   * ```
   */
  refresh(): Promise<ZitadelUserSnapshot> {
    return this.store.refresh();
  }

  /**
   * Resolves with the newest answer once no read is running, and reads first if there is none. On a
   * server it resolves with `loading` at once. It never rejects.
   *
   * @returns The newest user snapshot.
   * @example
   * ```ts
   * const { user } = await inject(ZitadelUserService).settled();
   * ```
   */
  settled(): Promise<ZitadelUserSnapshot> {
    return this.store.settled();
  }
}
