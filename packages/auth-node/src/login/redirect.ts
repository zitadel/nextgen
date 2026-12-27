import {
  fromWireAssurance,
  toWireAssurance,
  type ZitadelAssurance,
  type ZitadelWireAssurance,
} from "../authorize/authorize.ts";
import { defaultLoginPath, type ZitadelSignInOptions } from "../config/config.ts";
import type { ZitadelSealer } from "../credential/credential.ts";
import type {
  ZitadelIdpId,
  ZitadelResourceUrl,
  ZitadelScope,
  ZitadelTeamId,
  ZitadelProjectId,
} from "../identifier/identifier.ts";
import type { ZitadelServices } from "../port/port.ts";
import type { ZitadelUserSession } from "../session/session.ts";
import { cookieName, readCookies, setCookie } from "../session/sources.ts";

/**
 * What the login page must ask.
 */
export const ZitadelPrompt: {
  readonly None: "none";
  readonly Login: "login";
  readonly Consent: "consent";
  readonly SelectAccount: "select_account";
  readonly Create: "create";
} = Object.freeze({
  None: "none",
  Login: "login",
  Consent: "consent",
  SelectAccount: "select_account",
  Create: "create",
});

export type ZitadelPrompt = (typeof ZitadelPrompt)[keyof typeof ZitadelPrompt];

/**
 * What one login asks for.
 */
export interface ZitadelLoginStartOptions {
  /**
   * A path on the same site. A refused address is replaced by the default.
   */
  readonly returnTo?: string | undefined;
  readonly scopes?: readonly ZitadelScope[] | undefined;
  readonly team?: ZitadelTeamId | undefined;
  /**
   * The account name that the login page fills in.
   */
  readonly loginHint?: string | undefined;
  readonly idpHint?: ZitadelIdpId | undefined;
  readonly uiLocales?: readonly string[] | undefined;
  readonly prompt?: ZitadelPrompt | undefined;
  readonly assurance?: ZitadelAssurance | undefined;
  readonly resources?: readonly ZitadelResourceUrl[] | undefined;
  /**
   * Names the ZITADEL v4 project of each resource.
   */
  readonly projects?: ReadonlyMap<ZitadelResourceUrl, ZitadelProjectId> | undefined;
}

/**
 * A location and the cookies to set.
 */
export interface ZitadelRedirect {
  readonly kind: "redirect";
  readonly location: string;
  readonly cookies: readonly string[];
}

/**
 * The result of a finished login.
 */
export interface ZitadelLoginResult {
  readonly session: ZitadelUserSession;
  readonly cookies: readonly string[];
  readonly returnTo: string;
}

/**
 * Accepts a path of this site, or an address with the same origin as the
 * application. It refuses every form that a browser could read as another site.
 */
export const ZitadelReturnTo: {
  readonly resolve: (value: string | undefined, redirectUrl: string, fallback: string) => string;
} = Object.freeze({
  resolve(value: string | undefined, redirectUrl: string, fallback: string): string {
    // biome-ignore lint/suspicious/noControlCharactersInRegex: control characters are refused.
    if (!value || value !== value.trim() || /[\x00-\x1f\x7f\\]/.test(value)) {
      return fallback;
    }
    const base = new URL(redirectUrl);
    // Only a path, or a full address with a scheme: "orders" is neither.
    if (!value.startsWith("/") && !/^https?:\/\//i.test(value)) {
      return fallback;
    }
    const url = URL.parse(value, base);
    if (url === null || url.origin !== base.origin || url.username || url.password) {
      return fallback;
    }
    let path: string;
    try {
      path = decodeURIComponent(url.pathname);
    } catch {
      return fallback;
    }
    return path.startsWith("//") || path.startsWith("/\\")
      ? fallback
      : `${url.pathname}${url.search}${url.hash}`;
  },
});

/**
 * The record of one login. It never leaves the browser unsealed.
 */
export interface ZitadelLoginAttempt {
  readonly state: string;
  readonly nonce: string;
  readonly verifier: string;
  readonly return_to: string;
  readonly created_at: number;
  readonly team?: string | undefined;
  readonly assurance?: ZitadelAssurance | undefined;
  readonly resources?: readonly string[] | undefined;
  /**
   * The scopes of the login. A server does not repeat them in its answer when
   * it granted all of them.
   */
  readonly scopes?: readonly string[] | undefined;
  /**
   * The ZITADEL v4 project of each resource.
   */
  readonly projects?: Readonly<Record<string, string>> | undefined;
}

type WireAttempt = Omit<ZitadelLoginAttempt, "assurance"> & {
  readonly assurance?: ZitadelWireAssurance | undefined;
};

function toWireAttempt({ assurance, ...rest }: ZitadelLoginAttempt): WireAttempt {
  return { ...rest, assurance: toWireAssurance(assurance) };
}

function fromWireAttempt({ assurance, ...rest }: WireAttempt): ZitadelLoginAttempt {
  const found = fromWireAssurance(assurance);
  return { ...rest, ...(found && { assurance: found }) };
}

const attemptName = "zitadel-attempt";
/**
 * How long one login attempt is valid.
 */
export const attemptSeconds: number = 600;
const maxAttempts = 5;

/**
 * Keeps up to five login attempts in one sealed cookie, so that logins in two
 * tabs both succeed. An attempt is valid for ten minutes.
 *
 * @example
 * ```ts
 * const cookie = new ZitadelAttemptCookie(sealer, auth.services);
 * ```
 */
export class ZitadelAttemptCookie {
  readonly #sealer: ZitadelSealer;
  readonly #services: Pick<ZitadelServices, "clock">;
  readonly #secure: boolean;

  constructor(sealer: ZitadelSealer, services: Pick<ZitadelServices, "clock">, secure = true) {
    this.#sealer = sealer;
    this.#services = services;
    this.#secure = secure;
  }

  async read(request: Request): Promise<readonly ZitadelLoginAttempt[]> {
    const value = readCookies(request).get(cookieName(attemptName, this.#secure));
    const plain = value === undefined ? undefined : await this.#sealer.open("attempt", value);
    if (plain === undefined) {
      return [];
    }
    const now = this.#services.clock.now().getTime() / 1000;
    return (JSON.parse(plain) as WireAttempt[])
      .filter((one) => now < one.created_at + attemptSeconds)
      .map(fromWireAttempt);
  }

  /**
   * The `Set-Cookie` value. An empty list clears the cookie.
   */
  async write(attempts: readonly ZitadelLoginAttempt[]): Promise<string> {
    const name = cookieName(attemptName, this.#secure);
    // The oldest attempts are dropped until the cookie fits the browser limit.
    for (let list = attempts.slice(-maxAttempts); list.length > 0; list = list.slice(1)) {
      const value = await this.#sealer.seal("attempt", JSON.stringify(list.map(toWireAttempt)));
      if (value.length <= 4000) {
        return setCookie(name, value, attemptSeconds, this.#secure);
      }
    }
    return setCookie(name, "", 0, this.#secure);
  }
}

/**
 * The address of the login page of the hosted mode for a request: `loginPath`
 * with the requested path and query in `next`, and the sign-in options. A `next`
 * of the request or of `loginPath` is left out, so that redirects do not nest.
 * It is relative to the application.
 *
 * @example
 * ```ts
 * const page = loginPageUrl("/login", new URL(request.url), { teamId: "acme" });
 * ```
 */
export function loginPageUrl(
  loginPath: string,
  request: URL,
  options: ZitadelSignInOptions = {},
): string {
  const base = "http://app.invalid";
  const page = URL.parse(loginPath, base) ?? new URL(defaultLoginPath, base);
  const kept = request.search
    .slice(1)
    .split("&")
    .filter((pair) => pair !== "" && !new URLSearchParams(pair).has("next"));
  // The slashes are collapsed, so that `next` is never read as another host.
  const path = `/${request.pathname.replace(/^\/+/, "")}`;
  page.searchParams.set("next", kept.length > 0 ? `${path}?${kept.join("&")}` : path);
  const values = {
    account_name: options.accountName,
    flow_purpose: options.flowPurpose,
    team_id: options.teamId,
  };
  for (const [name, value] of Object.entries(values)) {
    if (value) {
      page.searchParams.set(name, value);
    }
  }
  page.searchParams.sort();
  return `${page.pathname}${page.search}${page.hash}`;
}

/**
 * Whether the query opens the login page with work to finish, so that a signed-in
 * user must see the page too.
 *
 * @example
 * ```ts
 * const pending = pendingSignIn(new URL(request.url).searchParams);
 * ```
 */
export function pendingSignIn(query: URLSearchParams): boolean {
  return (
    ["profiling", "reauth", "link_account"].includes(query.get("flow_purpose") ?? "") ||
    query.has("auth_request") ||
    query.has("flow")
  );
}
