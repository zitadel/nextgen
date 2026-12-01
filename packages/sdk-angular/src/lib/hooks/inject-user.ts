import { afterNextRender, computed, DestroyRef, inject, signal, type Signal } from "@angular/core";
import {
  type ZitadelSessionStoreOptions,
  type ZitadelUserSnapshot,
  userStore,
} from "@zitadel/sdk-core/session";

/**
 * The state {@link injectUser} returns: the user snapshot as signals and a way to read it again.
 *
 * The snapshot part is `status`, `user`, `error` and `isRefreshing`, each a read-only signal and
 * documented on {@link ZitadelUserSnapshot}. The user never carries a token.
 */
export type ZitadelUserResult = {
  /**
   * Where the read stands: `loading`, `authenticated`, `unauthenticated` or `error`.
   */
  status: Signal<ZitadelUserSnapshot["status"]>;
  /**
   * The signed-in user, or `null`. It holds no token.
   */
  user: Signal<ZitadelUserSnapshot["user"]>;
  /**
   * Why the latest read failed, or `null`.
   */
  error: Signal<ZitadelUserSnapshot["error"]>;
  /**
   * Whether a read is running while the last answer stays visible.
   */
  isRefreshing: Signal<ZitadelUserSnapshot["isRefreshing"]>;
  /**
   * Reads the session again and updates every component that uses the same project.
   *
   * @returns The user snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelUserSnapshot>;
};

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It shares the session read of {@link injectSession}, so a page that uses both causes one request.
 * It has the same status rules: `loading` means unknown, `error` means no answer, and neither means
 * signed out. Call it in an injection context, such as a component constructor.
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
 * @returns The user snapshot as signals and {@link ZitadelUserResult | refresh}.
 * @see {@link injectSession}
 */
export function injectUser(options: ZitadelSessionStoreOptions = {}): ZitadelUserResult {
  const store = userStore(options);
  const snapshot = signal(store.getServerSnapshot());
  let unsubscribe: (() => void) | undefined;
  afterNextRender(() => {
    unsubscribe = store.subscribe(() => snapshot.set(store.getSnapshot()));
    snapshot.set(store.getSnapshot());
  });
  inject(DestroyRef).onDestroy(() => {
    unsubscribe?.();
  });
  return {
    status: computed(() => snapshot().status),
    user: computed(() => snapshot().user),
    error: computed(() => snapshot().error),
    isRefreshing: computed(() => snapshot().isRefreshing),
    refresh: store.refresh,
  };
}
