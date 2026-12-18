import { inject, Injectable, type Signal } from "@angular/core";
import type { ZitadelSessionSnapshot } from "@zitadel/sdk-core/session";

import { SharedResources } from "./hooks/shared-resources.js";
import { ZITADEL_SESSION_STORE } from "./session-store.token.js";

/**
 * Whether a user is signed in, and who, as an injectable service.
 *
 * It is provided in the root injector, so inject it in a component, a resolver, an interceptor or
 * another service without registering anything. It reads {@link ZITADEL_SESSION_STORE}, which is the
 * store of {@link injectSession} and `sessionStore()` unless the application provides another one:
 * the whole application shares one answer and one request. It reads the project
 * that `configureZitadel()` set up.
 *
 * Every field is a read-only signal, so it works with zoneless change detection and `OnPush`. On a
 * server the status is `loading` and nothing is read. In a server-rendered page it starts as
 * `loading`.
 *
 * The signals are shared by the whole application and hold what the store holds, so a hydrating
 * page shows the answer in its first render if it arrived before that render. A service has no
 * render to wait for, which is why this differs from {@link injectSession}. When a server-rendered
 * page must hydrate with the server's `loading` markup, read the session in its component with
 * {@link injectSession}, which waits for that component's own render.
 *
 * `loading` means unknown and `error` means no answer. Neither means signed out. Code that must have
 * the answer before it decides anything awaits {@link ZitadelSessionService.settled}. To protect a
 * route, use the `signedIn()` guard of `@zitadel/sdk-angular/router`.
 *
 * @example
 * ```ts
 * import { Component, inject } from "@angular/core";
 * import { ZitadelSessionService } from "@zitadel/sdk-angular";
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
 *   protected readonly session = inject(ZitadelSessionService);
 * }
 * ```
 */
@Injectable({ providedIn: "root" })
export class ZitadelSessionService {
  private readonly store = inject(ZITADEL_SESSION_STORE);
  private readonly resources = inject(SharedResources);
  private readonly bound = this.resources.bind(this.store);

  /**
   * Where the read stands.
   */
  readonly status: Signal<ZitadelSessionSnapshot["status"]> = this.bound.status;

  /**
   * The client-safe identity of the signed-in user, or `null` unless the status is `authenticated`.
   */
  readonly session: Signal<ZitadelSessionSnapshot["session"]> = this.bound.session;

  /**
   * Why the latest read failed, or `null` when it succeeded. A failed refresh keeps the earlier
   * answer in {@link ZitadelSessionService.status} and reports the failure here.
   */
  readonly error: Signal<ZitadelSessionSnapshot["error"]> = this.bound.error;

  /**
   * Whether a read is running over an earlier answer.
   */
  readonly isRefreshing: Signal<boolean> = this.bound.isRefreshing;

  /**
   * Reads the session again and updates every reader of it.
   *
   * Call it after your code changes the session, for example after a sign-in that completed without
   * a navigation. It never rejects: a failed read resolves with a snapshot whose `error` is set.
   *
   * @returns The snapshot of the newest read.
   * @example
   * ```ts
   * await inject(ZitadelSessionService).refresh();
   * ```
   */
  refresh(): Promise<ZitadelSessionSnapshot> {
    return this.store.refresh();
  }

  /**
   * Resolves with the newest answer once no read is running, and reads first if there is none.
   *
   * Use it in a resolver or any other code that cannot continue on `loading`. A failed read is an
   * answer too and is kept, so call {@link ZitadelSessionService.refresh} to try again. On a server
   * it resolves with `loading` at once. While the application's initializers still run, it waits for
   * the project that one of them configures instead of answering `session.no_project`. It never
   * rejects.
   *
   * @returns The newest snapshot.
   * @example
   * ```ts
   * const { status } = await inject(ZitadelSessionService).settled();
   * ```
   */
  settled(): Promise<ZitadelSessionSnapshot> {
    return this.resources.settled(this.store);
  }
}
