import { afterNextRender, computed, DestroyRef, inject, signal, type Signal } from "@angular/core";
import {
  type ZitadelSessionSnapshot,
  type ZitadelSessionStoreOptions,
  sessionStore,
} from "@zitadel/sdk-core/session";

/**
 * The state {@link injectSession} returns: the session snapshot as signals and a way to read it
 * again.
 *
 * The snapshot part is `status`, `session`, `error` and `isRefreshing`, each a read-only Signal
 * that derives from one signal holding the whole snapshot. They are documented on
 * {@link ZitadelSessionSnapshot}. The session never carries a token, because the token is an
 * `HttpOnly` cookie that client code cannot read.
 */
export type ZitadelSessionResult = {
  /**
   * The status of the read: `loading`, `authenticated`, `unauthenticated` or `error`.
   */
  status: Signal<ZitadelSessionSnapshot["status"]>;
  /**
   * The signed-in user, or `null`. It holds no token.
   */
  session: Signal<ZitadelSessionSnapshot["session"]>;
  /**
   * The failed read, or `null`.
   */
  error: Signal<ZitadelSessionSnapshot["error"]>;
  /**
   * Whether a later read is running while the last answer stays visible.
   */
  isRefreshing: Signal<ZitadelSessionSnapshot["isRefreshing"]>;
  /**
   * Reads the session again and updates every component that uses the same project.
   *
   * Call it from the `onFlowComplete` callback of {@link ZitadelLogin} or the `onSignout`
   * callback of {@link ZitadelLogout} or {@link ZitadelSession} to update the UI in place instead
   * of waiting for the next page load. It resolves with the snapshot of the newest read, which can
   * be a read that started after this call, and it never rejects. A failed read resolves with a
   * snapshot whose `error` is set, and the earlier answer stays visible.
   *
   * @returns The snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelSessionSnapshot>;
};

/**
 * Reads whether a user is signed in, and who, for an app's own UI.
 *
 * Use it for header navigation, account menus and route guards, where the stock
 * {@link ZitadelSession} card is not enough. It binds Angular to {@link sessionStore} with a
 * signal: the first component that uses it asks the server, with the same `GET /sessions/me`
 * read that the {@link ZitadelSession} card performs, and every component that resolves to the
 * same project and proxy path shares that one read, so a header, a menu and a guard cause one
 * request. When the last component is destroyed, the read is dropped one microtask later, so a
 * later mount reads again.
 *
 * Call it in an injection context, such as a field initializer or the constructor of a component
 * or service, because it unsubscribes with `DestroyRef` when its owner is destroyed.
 *
 * On a server, and during hydration, the result is the `loading` status and nothing is read, so
 * the first client render matches the server markup. Treat `loading` as unknown, not as signed
 * out. A failed read does not mean signed out either: the `error` status means no answer exists
 * yet, and a later failed refresh keeps the last answer and reports `error` beside it, so
 * signed-in UI does not vanish on a transient failure. Do not redirect to the sign-in page on
 * `error`.
 *
 * Sign-in and sign-out navigate (`postSignInUrl`, `postSignOutUrl`), and the next page load reads
 * the session again. To update in place instead, call `refresh` from the widget callbacks.
 *
 * @example
 * ```ts
 * import { Component } from "@angular/core";
 * import { injectSession } from "@zitadel/sdk-angular";
 *
 * @Component({
 *   selector: "app-account-menu",
 *   template: `
 *     @switch (session.status()) {
 *       @case ("loading") {}
 *       @case ("error") { <span role="alert">Session unavailable</span> }
 *       @case ("authenticated") {
 *         <a href="/profile">{{ session.session()?.display ?? "Account" }}</a>
 *       }
 *       @default { <a href="/login">Sign in</a> }
 *     }
 *   `,
 * })
 * export class AccountMenu {
 *   protected readonly session = injectSession({ projectId: "296547382910273" });
 * }
 * ```
 *
 * @example
 * ```html
 * <!-- Update the menu in place after the widget signs the user in. -->
 * <zitadel-auth-login [onFlowComplete]="session.refresh" />
 * ```
 *
 * @param options - Which project to read: `project`, `projectId` and `proxyPath`, as the widgets
 *   take them. Unset values fall back to {@link configureZitadel}, and the proxy path then to
 *   `/__nextgen`. Without any project id the snapshot is an `error` with the code
 *   `session.no_project`, which is a misconfiguration and not a signed-out visitor.
 * @returns The snapshot signals and {@link ZitadelSessionResult | refresh}. The session holds
 *   `userId`, `identifier`, `identifierProperty` and `display`, and never a token.
 * @see {@link sessionStore}
 * @see {@link getSession}
 */
export function injectSession(options: ZitadelSessionStoreOptions = {}): ZitadelSessionResult {
  const store = sessionStore(options);
  const snapshot = signal(store.getServerSnapshot());
  let unsubscribe: (() => void) | undefined;
  // The subscription starts after the first browser render, so the server markup and the first
  // render are both `loading`. A shared read that already has an answer does not notify a new
  // subscriber, so the snapshot is read again once the subscription exists.
  afterNextRender(() => {
    unsubscribe = store.subscribe(() => snapshot.set(store.getSnapshot()));
    snapshot.set(store.getSnapshot());
  });
  inject(DestroyRef).onDestroy(() => {
    unsubscribe?.();
  });
  return {
    status: computed(() => snapshot().status),
    session: computed(() => snapshot().session),
    error: computed(() => snapshot().error),
    isRefreshing: computed(() => snapshot().isRefreshing),
    refresh: store.refresh,
  };
}
