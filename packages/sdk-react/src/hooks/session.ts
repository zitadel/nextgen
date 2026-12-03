import { type ZitadelSessionSnapshot, sessionStore } from "@zitadel/sdk-core/session";
import * as React from "react";

/**
 * The state {@link useSession} returns: the session snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `session`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelSessionSnapshot}. The session never carries a token, because the token
 * is an `HttpOnly` cookie that client code cannot read.
 */
export type ZitadelSessionResult = ZitadelSessionSnapshot & {
  /**
   * Reads the session again and updates every component on the page.
   *
   * Call it after your code changes the session, for example from a sign-out handler, to update
   * every component on the page without a page load. It resolves with the snapshot
   * of the newest read, which can be a read that started after this call, and it never rejects. A
   * failed read resolves with a snapshot whose `error` is set, and the earlier answer stays
   * visible.
   *
   * @returns The snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelSessionSnapshot>;
};

/**
 * Reads whether a user is signed in, and who, for an app's own UI.
 *
 * Use it for header navigation, account menus and other UI, where the stock
 * {@link ZitadelSession} card is not enough. A route guard or loader is not a component: there,
 * await {@link sessionStore}`().settled()` in the browser. It binds the framework's reactivity to
 * {@link sessionStore}. The first component that uses it asks the server, with the same
 * `GET /sessions/me` read that the {@link ZitadelSession} card performs, and every component that
 * is on the page shares that one read, so a header, a menu and a profile link cause one
 * request. The
 * project comes from `configureZitadel()`, and the answer is kept for the rest of the page's life,
 * so a component that mounts later reuses it instead of asking again. The store reads again on
 * refresh, on sign-out, and when a later mount finds that the last read failed. A mounted hook
 * reads again only on refresh: a change of the configuration does not restart it, and the next
 * refresh reads the newly configured project.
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
 * ```tsx
 * import { useSession } from "@zitadel/sdk-react";
 *
 * export function AccountMenu() {
 *   const { status, session } = useSession();
 *   if (status === "loading") {
 *     return null;
 *   }
 *   if (status === "error") {
 *     return <span role="alert">Session unavailable</span>;
 *   }
 *   return status === "authenticated"
 *     ? <a href="/profile">{session?.display ?? session?.identifier ?? "Account"}</a>
 *     : <a href="/login">Sign in</a>;
 * }
 * ```
 *
 * @example
 * ```tsx
 * import { ZitadelSession, useSession } from "@zitadel/sdk-react";
 *
 * export function Account() {
 *   const { refresh } = useSession();
 *   return <ZitadelSession postSignOutUrl="/login" onSignout={() => refresh()} />;
 * }
 * ```
 *
 * @returns The session snapshot and {@link ZitadelSessionResult | refresh}, in the form the
 *   framework reads. The session holds `userId`, `identifier`, `identifierProperty` and `display`,
 *   and never a token.
 * @see {@link sessionStore}
 * @see {@link getSession}
 */
export function useSession(): ZitadelSessionResult {
  const store = sessionStore();
  const snapshot = React.useSyncExternalStore(
    store.subscribe,
    store.getSnapshot,
    store.getServerSnapshot,
  );
  return React.useMemo(() => ({ ...snapshot, refresh: store.refresh }), [snapshot, store]);
}
