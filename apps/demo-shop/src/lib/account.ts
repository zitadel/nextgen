/**
 * Shop's own sign-in session: a small cookie that says which of Shop's users
 * is signed in, signed with HMAC-SHA256 so the browser cannot change it. It
 * holds no state on the server, so every process of a serverless host reads
 * the same cookie the same way, and the sign-in proxy (where Shop vouches for
 * its user, on-ramp.md §2) can read it as well as a page can.
 *
 * WebCrypto only, so it runs wherever Next.js runs the proxy.
 */
export const ACCOUNT_COOKIE = "shop_account";

/** How long Shop's own sign-in lasts. */
export const ACCOUNT_TTL_SECONDS = 12 * 60 * 60;

/**
 * The key cookies are signed with. A deployment sets `SHOP_SESSION_SECRET`;
 * without it, a fixed development key, so `next dev` works out of the box.
 */
const DEV_SECRET = "shop-dev-session-secret-not-for-production";

export const sessionSecret = (env: Readonly<Record<string, string | undefined>> = process.env) =>
  env.SHOP_SESSION_SECRET || DEV_SECRET;

export interface AccountSession {
  /** Shop's own user id. */
  readonly userId: string;
  /** Unix seconds. */
  readonly expiresAt: number;
}

const encoder = new TextEncoder();

const base64url = (bytes: Uint8Array): string =>
  btoa(String.fromCharCode(...bytes))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");

const fromBase64url = (text: string): Uint8Array<ArrayBuffer> =>
  Uint8Array.from(atob(text.replace(/-/g, "+").replace(/_/g, "/")), (char) => char.charCodeAt(0));

const key = (secret: string): Promise<CryptoKey> =>
  crypto.subtle.importKey("raw", encoder.encode(secret), { name: "HMAC", hash: "SHA-256" }, false, [
    "sign",
    "verify",
  ]);

/** The cookie value for `userId`, good for {@link ACCOUNT_TTL_SECONDS}. */
export async function sealAccount(
  userId: string,
  secret: string,
  now = Date.now(),
): Promise<string> {
  const body = base64url(
    encoder.encode(
      JSON.stringify({ sub: userId, exp: Math.floor(now / 1000) + ACCOUNT_TTL_SECONDS }),
    ),
  );
  const signature = await crypto.subtle.sign("HMAC", await key(secret), encoder.encode(body));
  return `${body}.${base64url(new Uint8Array(signature))}`;
}

/** The session a cookie value holds, or `undefined` when it is missing, forged or expired. */
export async function openAccount(
  value: string | undefined,
  secret: string,
  now = Date.now(),
): Promise<AccountSession | undefined> {
  const [body, signature, extra] = (value ?? "").split(".");
  if (!body || !signature || extra !== undefined) {
    return undefined;
  }
  let claims: { sub?: unknown; exp?: unknown };
  try {
    const valid = await crypto.subtle.verify(
      "HMAC",
      await key(secret),
      fromBase64url(signature),
      encoder.encode(body),
    );
    if (!valid) {
      return undefined;
    }
    claims = JSON.parse(new TextDecoder().decode(fromBase64url(body)));
  } catch {
    return undefined;
  }
  if (typeof claims.sub !== "string" || typeof claims.exp !== "number") {
    return undefined;
  }
  if (claims.exp * 1000 <= now) {
    return undefined;
  }
  return { userId: claims.sub, expiresAt: claims.exp };
}

/** The value of one cookie in a `Cookie` header. */
export function cookieValue(header: string | null, name: string): string | undefined {
  for (const part of (header ?? "").split(";")) {
    const [found, ...rest] = part.trim().split("=");
    if (found === name) {
      return decodeURIComponent(rest.join("="));
    }
  }
  return undefined;
}
