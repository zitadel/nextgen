import { useBindResource } from "./bind-resource.js";
import type { ZitadelSessionResult } from "./types.js";

/**
 * Reads whether a user is signed in, and who, for an app's own UI.
 *
 * Use it for header navigation, account menus and other UI, where the stock {@link ZitadelSession}
 * card is not enough. A route guard or loader is not a component: there, await {@link
 * sessionStore}`().settled()` in the browser. It binds the framework's reactivity to {@link
 * sessionStore}. The first component that uses it asks the server, with the same `GET /sessions/me`
 * read that the {@link ZitadelSession} card performs, and every component that is on the page
 * shares that one read, so a header, a menu and a profile link cause one request. The project comes
 * from `configureZitadel()`. The answer is kept for the rest of the page's life, so a component
 * that mounts later reuses it instead of asking again; the store reads again on refresh, on
 * sign-out, when another tab of the site signs in or out with the components, when the Back button
 * restores the page and once `configureZitadel()` supplies a missing project. A failed read is kept
 * until one of these reads again.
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
 * state; read the session after the next page load instead.
 *
 * The project and proxy path come from `configureZitadel()`. Without a project id the snapshot is an
 * `error` with the code `session.no_project`, which is a misconfiguration and not a signed-out visitor.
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
 */
export function useSession(): ZitadelSessionResult {
  return useBindResource("useSession", "session");
}
