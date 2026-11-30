import { $, useStore, useVisibleTask$ } from "@qwik.dev/core";
import {
  type ZitadelSessionSnapshot,
  type ZitadelSessionStoreOptions,
  sessionStore,
} from "@zitadel/sdk-core/session";

/**
 * The state {@link useSession} returns: the session snapshot and a way to read it again.
 *
 * The snapshot part is a Qwik store of plain data: `status`, `session`, `error` and `isRefreshing`.
 * They are documented on {@link ZitadelSessionSnapshot}. Read them in the component's JSX or in a
 * `track` call, and Qwik updates what depends on them when a read finishes. Reading them in the
 * component body also tracks them, but do not destructure the result before the JSX, because
 * a copied value no longer updates. The session never carries a token, because the token is an
 * `HttpOnly` cookie that client code cannot read.
 */
export type ZitadelSessionResult = ZitadelSessionSnapshot & {
  /**
   * Reads the session again and updates every component that uses the same project.
   *
   * Call it from the `onFlowComplete$` callback of {@link ZitadelLogin} or the `onSignout$`
   * callback of {@link ZitadelLogout} or {@link ZitadelSession} to update the UI in place instead
   * of waiting for the next page load. It resolves with the snapshot of the newest read, which can
   * be a read that started after this call, and it never rejects. A failed read resolves with a
   * snapshot whose `error` is set, and the earlier answer stays visible.
   *
   * It is a Qwik QRL, so it is serializable and callable from other QRLs and event handlers.
   *
   * @returns The snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelSessionSnapshot>;
};

/**
 * Reads whether a user is signed in, and who, for an app's own UI.
 *
 * Use it for header navigation, account menus and route guards, where the stock
 * {@link ZitadelSession} card is not enough. It binds a Qwik store to {@link sessionStore}: the
 * first component that uses it asks the server, with the same `GET /sessions/me` read that the
 * {@link ZitadelSession} card performs, and every component that resolves to the same project and
 * proxy path shares that one read, so a header, a menu and a guard cause one request. When the
 * last component leaves, the read is dropped one microtask later, so a later mount reads again.
 *
 * On a server, and in the first server-rendered markup, the hook returns the `loading` status and
 * reads nothing, and the store is serialized into the resumable page. The subscription starts in
 * the browser, in a visible task, and ends when the component is cleaned up. Treat `loading` as
 * unknown, not as signed out. A failed read does not mean signed out either: the `error` status
 * means no answer exists yet, and a later failed refresh keeps the last answer and reports `error`
 * beside it, so signed-in UI does not vanish on a transient failure. Do not redirect to the
 * sign-in page on `error`.
 *
 * Sign-in and sign-out navigate (`postSignInUrl`, `postSignOutUrl`), and the next page load reads
 * the session again. To update in place instead, call `refresh` from the widget callbacks.
 *
 * @example
 * ```tsx
 * import { component$ } from "@qwik.dev/core";
 * import { useSession } from "@zitadel/sdk-qwik";
 *
 * export const AccountMenu = component$(() => {
 *   const session = useSession({ projectId: "296547382910273" });
 *   if (session.status === "loading") {
 *     return null;
 *   }
 *   if (session.status === "error") {
 *     return <span role="alert">Session unavailable</span>;
 *   }
 *   return session.status === "authenticated"
 *     ? <a href="/profile">{session.session?.display ?? session.session?.identifier ?? "Account"}</a>
 *     : <a href="/login">Sign in</a>;
 * });
 * ```
 *
 * @example
 * ```tsx
 * // Update the menu in place after the widget signs the user in.
 * import { component$ } from "@qwik.dev/core";
 * import { ZitadelLogin, useSession } from "@zitadel/sdk-qwik";
 *
 * export const SignIn = component$(() => {
 *   const { refresh } = useSession();
 *   return <ZitadelLogin onFlowComplete$={() => refresh()} />;
 * });
 * ```
 *
 * @param options - Which project to read: `project`, `projectId` and `proxyPath`, as the widgets
 *   take them. Unset values fall back to {@link configureZitadel}, and the proxy path then to
 *   `/__nextgen`. Without any project id the snapshot is an `error` with the code
 *   `session.no_project`, which is a misconfiguration and not a signed-out visitor.
 * @returns The snapshot and {@link ZitadelSessionResult | refresh}. The session holds `userId`,
 *   `identifier`, `identifierProperty` and `display`, and never a token.
 * @see {@link sessionStore}
 * @see {@link getSession}
 */
export function useSession(options: ZitadelSessionStoreOptions = {}): ZitadelSessionResult {
  const state = useStore<ZitadelSessionResult>(
    {
      ...sessionStore(options).getServerSnapshot(),
      refresh: $(() => sessionStore(options).refresh()),
    },
    { deep: false },
  );
  // biome-ignore lint/correctness/noQwikUseVisibleTask: the subscription must start in the browser only, so the server render stays `loading` and reads nothing.
  useVisibleTask$(
    ({ cleanup }) => {
      const store = sessionStore(options);
      const apply = (): void => {
        const snapshot = store.getSnapshot();
        state.status = snapshot.status;
        state.session = snapshot.session;
        state.error = snapshot.error;
        state.isRefreshing = snapshot.isRefreshing;
      };
      apply();
      cleanup(store.subscribe(apply));
    },
    { strategy: "document-ready" },
  );
  return state;
}
