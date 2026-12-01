import { type Readable, readable } from "svelte/store";
import {
  type ZitadelSessionStoreOptions,
  requireHookContext,
  sessionStore,
} from "@zitadel/sdk-core/session";
import type { ZitadelSessionResult } from "./types";

/**
 * Reads whether a user is signed in, and who, for an app's own UI.
 *
 * Use it for header navigation, account menus and route guards, where the stock
 * {@link ZitadelSession} card is not enough. It binds the framework's reactivity to
 * {@link sessionStore}. The first component that uses it asks the server, with the same
 * `GET /sessions/me` read that the {@link ZitadelSession} card performs, and every component that
 * passes the same options shares that one read, so a header, a menu and a guard cause one request.
 * Handles are keyed on the options as passed, and the project is read per request. When the last
 * component leaves, the answer is kept for one second and then dropped, so a mount after that reads
 * again.
 *
 * On a server, and during hydration, the hook reports the `loading` status and reads nothing, so
 * the first client render matches the server markup. Treat `loading` as unknown, not as signed out.
 * A failed read does not mean signed out either: the `error` status means no answer exists yet, and
 * a later failed refresh keeps the last answer and reports `error` beside it, so signed-in UI does
 * not vanish on a transient failure. Do not redirect to the sign-in page on `error`.
 *
 * Sign-in and sign-out navigate (`postSignInUrl`, `postSignOutUrl`), and the next page load reads
 * the session again. Sign-out can refresh the UI in place: the sign-out handler of the stock
 * session card runs after the session cookie is cleared, so calling refresh there updates every
 * component. The stock login widget sets the session cookie only when post-sign-in-url is set,
 * after its flow-complete event, so a refresh inside the flow-complete handler reads the previous
 * state; read the session after the next page load instead. The zero-argument form reads the
 * project that configureZitadel() set up in this browser page.
 *
 * @example
 * ```html
 * <script lang="ts">
 *   import { zitadelSession } from "@zitadel/sdk-svelte";
 *
 *   const session = zitadelSession({ projectId: "296547382910273" });
 * </script>
 *
 * {#if $session.status === "loading"}
 *   <span></span>
 * {:else if $session.status === "error"}
 *   <span role="alert">Session unavailable</span>
 * {:else if $session.status === "authenticated"}
 *   <a href="/profile">{$session.session?.display ?? $session.session?.identifier ?? "Account"}</a>
 * {:else}
 *   <a href="/login">Sign in</a>
 * {/if}
 * ```
 *
 * @example
 * ```html
 * <script lang="ts">
 *   import { ZitadelSession, zitadelSession } from "@zitadel/sdk-svelte";
 *
 *   const session = zitadelSession();
 * </script>
 *
 * <ZitadelSession onSignout={() => session.refresh()} />
 * ```
 *
 * @param options - Which project to read: `project`, `projectId` and `proxyPath`, as the widgets
 *   take them. Unset values fall back to `configureZitadel()`, and the proxy path then to
 *   `/__nextgen`. Without any project id the snapshot is an `error` with the code
 *   `session.no_project`, which is a misconfiguration and not a signed-out visitor.
 * @returns The session snapshot and {@link ZitadelSessionResult | refresh}, in the form the
 *   framework reads. The session holds `userId`, `identifier`, `identifierProperty` and `display`,
 *   and never a token.
 * @see {@link sessionStore}
 */
export function zitadelSession(
  options: ZitadelSessionStoreOptions = {},
): Readable<ZitadelSessionResult> & Pick<ZitadelSessionResult, "refresh"> {
  requireHookContext("zitadelSession");
  const store = sessionStore(options);
  const initial: ZitadelSessionResult = { ...store.getServerSnapshot(), refresh: store.refresh };
  const { subscribe } = readable<ZitadelSessionResult>(initial, (set) => {
    let active = true;
    const update = (): void => {
      set({ ...store.getSnapshot(), refresh: store.refresh });
    };
    const unsubscribe = store.subscribe(update);
    queueMicrotask(() => {
      if (active) {
        update();
      }
    });
    return () => {
      active = false;
      unsubscribe();
    };
  });
  const refresh = store.refresh;
  return { subscribe, refresh };
}
