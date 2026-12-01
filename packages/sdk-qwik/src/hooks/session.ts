import { $, useStore, useVisibleTask$ } from "@qwik.dev/core";
import {
  type ZitadelSessionSnapshot,
  type ZitadelSessionStoreOptions,
  sessionStore,
  requireHookContext,
} from "@zitadel/sdk-core/session";

/**
 * The state {@link useSession} returns: the session snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `session`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelSessionSnapshot}. Read them in the component's JSX or in a `track`
 * call, and Qwik updates what depends on them when a read finishes. Do not destructure the result
 * before the JSX, because a copied value no longer updates. The session never carries a token,
 * because the token is an `HttpOnly` cookie that client code cannot read.
 */
export type ZitadelSessionResult = ZitadelSessionSnapshot & {
  /**
   * Reads the session again and updates every component that uses the same project.
   *
   * Call it after your code changes the session, for example from a sign-out handler, to update
   * every component that uses the same project without a page load. It resolves with the snapshot
   * of the newest read, which can be a read that started after this call, and it never rejects. A
   * failed read resolves with a snapshot whose `error` is set, and the earlier answer stays
   * visible.
   *
   * It is a Qwik QRL, so it is serializable and callable from other QRLs and event handlers.
   *
   * @returns The snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelSessionSnapshot>;
};

type Mutable<T> = { -readonly [K in keyof T]: T[K] };

/**
 * Reads whether a user is signed in, and who, for an app's own UI.
 *
 * Use it for header navigation, account menus and route guards, where the stock
 * {@link ZitadelSession} card is not enough. It binds the framework's reactivity to
 * {@link sessionStore}. The first component that uses it asks the server, with the same
 * `GET /sessions/me` read that the {@link ZitadelSession} card performs, and every component that
 * resolves to the same project and proxy path shares that one read, so a header, a menu and a guard
 * cause one request. When the last component leaves, the read is dropped one microtask later, so a
 * later mount reads again.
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
 * import { component$ } from "@qwik.dev/core";
 * import { ZitadelSession, useSession } from "@zitadel/sdk-qwik";
 *
 * export const AccountCard = component$(() => {
 *   const session = useSession();
 *   return <ZitadelSession onSignout$={() => session.refresh()} />;
 * });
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
 * @see {@link getSession}
 */
export function useSession(options: ZitadelSessionStoreOptions = {}): ZitadelSessionResult {
  requireHookContext("useSession", true);
  const state = useStore<Mutable<ZitadelSessionResult>>(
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
