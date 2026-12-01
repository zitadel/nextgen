import { afterNextRender, computed, DestroyRef, inject, signal } from "@angular/core";
import {
  type ZitadelSessionStoreOptions,
  requireHookContext,
  userStore,
} from "@zitadel/sdk-core/session";
import type { ZitadelUserResult } from "./types.js";

/**
 * Reads the signed-in user, for an app's own UI that only needs who is signed in.
 *
 * It shares the session read of the same options, so a page that uses both with the same options
 * causes one request. Handles are keyed on the options as passed, and the project is read per
 * request. It has the same status rules: `loading` means unknown, `error` means no answer, and
 * neither means signed out.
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
export function injectUser(options: ZitadelSessionStoreOptions = {}): ZitadelUserResult {
  requireHookContext("injectUser");
  const store = userStore(options);
  const initial = store.getServerSnapshot();
  const snapshot = signal(initial);
  let unsubscribe = (): void => {};
  afterNextRender(() => {
    const update = (): void => {
      snapshot.set(store.getSnapshot());
    };
    unsubscribe = store.subscribe(update);
    update();
  });
  const refresh = store.refresh;
  inject(DestroyRef).onDestroy(() => {
    unsubscribe();
  });
  return {
    status: computed(() => snapshot().status),
    user: computed(() => snapshot().user),
    error: computed(() => snapshot().error),
    isRefreshing: computed(() => snapshot().isRefreshing),
    refresh,
  };
}
