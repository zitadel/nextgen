import { getOwner } from "solid-js";
import {
  type ZitadelSessionSnapshot,
  type ZitadelSessionStoreOptions,
  sessionStore,
  requireHookContext,
} from "@zitadel/sdk-core/session";
import { onCleanup, onMount } from "solid-js";
import { createStore, reconcile } from "solid-js/store";

/**
 * The state {@link createSession} returns: the session snapshot and a way to read it again.
 *
 * The snapshot part is flat plain data: `status`, `session`, `error` and `isRefreshing`. They are
 * documented on {@link ZitadelSessionSnapshot}. Read them by property access, so that
 * `result.status` stays reactive in JSX; do not destructure them, because that reads them once. The
 * session never carries a token, because the token is an `HttpOnly` cookie that client code cannot
 * read.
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
   * @returns The snapshot of the newest read.
   */
  refresh: () => Promise<ZitadelSessionSnapshot>;
};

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
 * import { createSession } from "@zitadel/sdk-solid";
 * import { Show } from "solid-js";
 *
 * export function AccountMenu() {
 *   const session = createSession({ projectId: "296547382910273" });
 *   return (
 *     <Show when={session.status !== "loading"}>
 *       <Show when={session.status !== "error"} fallback={<span role="alert">Session unavailable</span>}>
 *         <Show when={session.status === "authenticated"} fallback={<a href="/login">Sign in</a>}>
 *           <a href="/profile">{session.session?.display ?? session.session?.identifier ?? "Account"}</a>
 *         </Show>
 *       </Show>
 *     </Show>
 *   );
 * }
 * ```
 *
 * @example
 * ```tsx
 * import { ZitadelSession, createSession } from "@zitadel/sdk-solid";
 *
 * export function AccountCard() {
 *   const session = createSession();
 *   return <ZitadelSession onSignout={() => session.refresh()} />;
 * }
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
export function createSession(options: ZitadelSessionStoreOptions = {}): ZitadelSessionResult {
  requireHookContext("createSession", getOwner() !== null);
  const store = sessionStore(options);
  const [snapshot, setSnapshot] = createStore<ZitadelSessionSnapshot>({
    ...store.getServerSnapshot(),
  });
  onMount(() => {
    const update = (): void => {
      setSnapshot(reconcile({ ...store.getSnapshot() }));
    };
    const unsubscribe = store.subscribe(update);
    update();
    onCleanup(unsubscribe);
  });
  return {
    get status() {
      return snapshot.status;
    },
    get session() {
      return snapshot.session;
    },
    get error() {
      return snapshot.error;
    },
    get isRefreshing() {
      return snapshot.isRefreshing;
    },
    refresh: store.refresh,
  };
}
