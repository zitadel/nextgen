import type { ZitadelApi } from "@zitadel/api/client";

import type { SeedContext } from "./seed";
import type { MintedSession, SeededUser } from "./types";

/**
 * The server's session cookie under its canonical name
 * (internal/api/session.go, ADR 083): the name a direct call to the server
 * sends, over any transport. A browser holds it under
 * {@link browserSessionCookieName}.
 */
export const SESSION_COOKIE_NAME = "__Host-zitadel_session";

/**
 * Whether a session cookie a browser holds for `url` is `Secure`, and so
 * carries the `__Host-` prefix: always, but over plain http to a loopback host,
 * where the server leaves `Secure` out for Safari. Without a URL, a local dev
 * server's answer: no.
 */
export function secureSessionCookie(url?: string | URL): boolean {
  if (url === undefined) {
    return false;
  }
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return true;
  }
  const host = parsed.hostname.toLowerCase();
  return (
    parsed.protocol !== "http:" ||
    !(host === "localhost" || host === "[::1]" || /^127(?:\.\d{1,3}){3}$/.test(host))
  );
}

/**
 * The server's session cookie as a browser at `url` holds it: the canonical
 * `__Host-zitadel_session`, or `zitadel_session` over plain http to a loopback
 * host (ADR 083). Without a URL, the loopback name. An app behind a proxy that
 * passes the server's cookie through, such as an SPA's in production, keeps
 * its session under this name.
 */
export function browserSessionCookieName(url?: string | URL): string {
  return secureSessionCookie(url) ? SESSION_COOKIE_NAME : "zitadel_session";
}

/**
 * The cookie an app at `url` keeps its session in on its own origin behind a
 * server SDK (Next.js, Nuxt, SvelteKit, SolidStart, TanStack Start, Astro, Remix, Qwik
 * Router) or the dev proxy an SPA's SDK docs show: the browser's
 * name of the server's cookie with the project id appended,
 * `zitadel_session_<projectId>` over plain http to a loopback host and
 * `__Host-zitadel_session_<projectId>` otherwise. Without a URL, the loopback
 * name. The proxy renames the server's cookie, so the apps and the Console on
 * one host keep a session each (ADR 073, ADR 083).
 *
 * Mirrors `sessionCookieName` in `@zitadel/sdk-core`, including the
 * percent-encoding of every byte outside `[A-Za-z0-9_-]`.
 */
export function sessionCookieName(projectId: string, url?: string | URL): string {
  let name = `${browserSessionCookieName(url)}_`;
  for (const byte of new TextEncoder().encode(projectId)) {
    const char = String.fromCharCode(byte);
    name += /[A-Za-z0-9_-]/.test(char)
      ? char
      : `%${byte.toString(16).toUpperCase().padStart(2, "0")}`;
  }
  return name;
}

/**
 * Sign a seeded password user in, as the server of an app with its own login
 * page does: one call with the project secret. A project that asks for more
 * than a password, such as a second factor, fails loudly by design.
 *
 * @param client - The API client, authenticated with the project secret.
 * @param context - The project the user is in.
 * @param user - Who to sign in.
 * @param origin - The origin to sign in on, one of the project's.
 * @returns The session, and the cookie that carries it.
 */
export async function mintSession(
  client: ZitadelApi,
  context: SeedContext,
  user: SeededUser,
  origin: string | undefined,
): Promise<MintedSession> {
  if (origin === undefined) {
    throw new Error(
      "seed.session: a sign-in runs on one of the project's origins. Pass `origin` to " +
        "seedSession() (the Playwright fixtures pass the suite's baseURL) or `appOrigins` to " +
        "startLocalZitadel().",
    );
  }
  const answer = await client.createSignIn(context.projectId, {
    origin,
    identifier: user.email,
    password: user.password,
  });
  const { session, session_token: sessionToken } = answer;
  if (!session || !sessionToken) {
    const asked = answer.actions.map((action) => action.type).join(", ");
    throw new Error(
      `seed.session signs in with a password only, and this project also asks for: ${asked}. ` +
        "Log in through the UI for projects with additional factors.",
    );
  }
  return {
    user,
    sessionToken,
    expiresAt: session.expires_at,
    cookie: {
      name: SESSION_COOKIE_NAME,
      value: sessionToken,
      httpOnly: true,
      secure: true,
      sameSite: "Lax",
      path: "/",
    },
  };
}
