import { server } from "../telemetry/channel.ts";
import { ZitadelAttributes } from "../telemetry/telemetry.ts";
import { observe } from "../telemetry/channel.ts";
import type { ZitadelSealer } from "../credential/credential.ts";
import type { ZitadelAuthConfig } from "../config/config.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import type {
  ZitadelClientId,
  ZitadelServerSessionId,
  ZitadelUserId,
} from "../identifier/identifier.ts";
import { base64Url, hasTypeOrNone, type ZitadelAlgorithm, ZitadelJwt } from "../jose/jose.ts";
import type { ZitadelKeySet } from "../jose/keyset.ts";
import type { ZitadelTokenClient } from "../grant/grant.ts";
import { ZitadelReturnTo, type ZitadelRedirect } from "../login/redirect.ts";
import type { ZitadelServerMetadata } from "../metadata/metadata.ts";
import { randomValue } from "../authorize/authorize.ts";
import type { ZitadelCallOptions, ZitadelServices } from "../port/port.ts";
import type { ZitadelSessions } from "../session/session.ts";
import {
  cookieName,
  readCookies,
  setCookie,
  type ZitadelSessionIndex,
} from "../session/sources.ts";

// A path of this site. A browser reads "//" and "/\" as the start of another
// one, so this is the last check before a value is redirected to.
function localReturn(value: string | undefined, redirectUrl: string, fallback: string): string {
  const path = ZitadelReturnTo.resolve(value, redirectUrl, fallback);
  const local = path.startsWith("/") && !path.startsWith("//") && !path.startsWith("/\\");
  return local ? path : fallback;
}

/**
 * What a logout does.
 */
export interface ZitadelLogoutStartOptions {
  readonly returnTo?: string | undefined;
  /**
   * Cancel the tokens at the server first, RFC 7009.
   */
  readonly revokeTokens?: boolean | undefined;
}

/**
 * Accepts one kind of logout message.
 */
export interface ZitadelLogoutReceiver {
  receive(request: Request): Promise<Response>;
}

/**
 * The sessions that must end.
 */
export interface ZitadelLogoutTarget {
  readonly userId?: ZitadelUserId | undefined;
  readonly serverSessionId?: ZitadelServerSessionId | undefined;
}

const event = "http://schemas.openid.net/event/backchannel-logout";

function isObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

// The time does not show how much of a guessed state is right.
function sameState(expected: string, found: string): boolean {
  let difference = expected.length ^ found.length;
  for (let index = 0; index < expected.length; index++) {
    difference |= expected.charCodeAt(index) ^ found.charCodeAt(index);
  }
  return difference === 0;
}

/**
 * OpenID Connect Back-Channel Logout. It needs a session store with an index.
 *
 * @example
 * ```ts
 * const response = await auth.logout.backChannel().receive(request);
 * ```
 */
class ZitadelBackChannelReceiver implements ZitadelLogoutReceiver {
  readonly #parts: {
    readonly config: ZitadelAuthConfig;
    readonly services: ZitadelServices;
    readonly metadata: (options?: ZitadelCallOptions) => Promise<ZitadelServerMetadata>;
    readonly keys: (options?: ZitadelCallOptions) => Promise<Pick<ZitadelKeySet, "keys">>;
    readonly algorithms?: readonly ZitadelAlgorithm[] | undefined;
  } & { readonly index: ZitadelSessionIndex };

  constructor(
    parts: {
      readonly config: ZitadelAuthConfig;
      readonly services: ZitadelServices;
      readonly metadata: (options?: ZitadelCallOptions) => Promise<ZitadelServerMetadata>;
      readonly keys: (options?: ZitadelCallOptions) => Promise<Pick<ZitadelKeySet, "keys">>;
      readonly algorithms?: readonly ZitadelAlgorithm[] | undefined;
    } & { readonly index: ZitadelSessionIndex },
  ) {
    this.#parts = parts;
  }

  receive(request: Request): Promise<Response> {
    const attributes = { [ZitadelAttributes.logoutKind]: "back_channel" };
    return observe(ZitadelAttributes.spanLogoutReceive, attributes, () => this.#receive(request));
  }

  async #receive(request: Request): Promise<Response> {
    const headers = { "cache-control": "no-store" };
    if (request.method !== "POST") {
      return new Response(null, { status: 405, headers });
    }
    try {
      const { target, mark, lifeSeconds } = await this.#read(request);
      const { index } = this.#parts;
      if (target.serverSessionId !== undefined) {
        await index.deleteByServerSession(target.serverSessionId);
      } else if (target.userId !== undefined) {
        await index.deleteByUser(target.userId);
      }
      // Marked after the delete, so that a failed delete can be sent again. Of two
      // equal messages at the same moment only one is accepted.
      if (!(await this.#parts.services.cache.addIfAbsent(mark, lifeSeconds))) {
        throw new ZitadelAuthError("proof_repeated", {});
      }
      return new Response(null, { status: 200, headers });
    } catch (error) {
      // 400 tells the server that the message is wrong, 503 that it can try again.
      const retry = ZitadelAuthError.is(error) ? error.temporary : true;
      return new Response(null, { status: retry ? 503 : 400, headers });
    }
  }

  async #read(
    request: Request,
  ): Promise<{ target: ZitadelLogoutTarget; mark: string; lifeSeconds: number }> {
    const { config, services } = this.#parts;
    const token = new URLSearchParams(await formText(request)).get("logout_token");
    if (!token) {
      throw new ZitadelAuthError("token_invalid", {});
    }
    const metadata = await this.#parts.metadata({ signal: request.signal });
    const keys = await this.#parts.keys({ signal: request.signal });
    const claims = await new ZitadelJwt({
      clock: services.clock,
      leewaySeconds: config.leewaySeconds,
      algorithms: this.#parts.algorithms,
    }).verify(token, (kid) => keys.keys(kid), {
      issuer: metadata.issuer,
      audiences: [config.clientId as ZitadelClientId],
    });
    const events = claims.events;
    const { sub, sid, jti, nonce, iat } = claims;
    // The type is optional. ZITADEL v4 sends `JWT`, the standard says `logout+jwt`.
    if (
      !hasTypeOrNone(token, ["logout+jwt", "jwt"]) ||
      !isObject(events) ||
      !isObject(events[event]) ||
      nonce !== undefined ||
      typeof iat !== "number" ||
      typeof jti !== "string" ||
      jti === "" ||
      (typeof sub !== "string" && typeof sid !== "string")
    ) {
      throw new ZitadelAuthError("token_invalid", {});
    }
    const digest = await crypto.subtle.digest(
      "SHA-256",
      new TextEncoder().encode([metadata.issuer, jti].join("\n")),
    );
    const mark = `zitadel:replay:logout:${base64Url(new Uint8Array(digest))}`;
    const left =
      (typeof claims.exp === "number" ? claims.exp : 0) -
      services.clock.now().getTime() / 1000 +
      (config.leewaySeconds ?? 0);
    const lifeSeconds = Math.max(Math.ceil(left), 1);
    if ((await services.cache.get(mark)) !== undefined) {
      throw new ZitadelAuthError("proof_repeated", {});
    }
    const target = {
      userId: typeof sub === "string" ? (sub as ZitadelUserId) : undefined,
      serverSessionId: typeof sid === "string" ? (sid as ZitadelServerSessionId) : undefined,
    };
    return { target, mark, lifeSeconds };
  }
}

// Anybody can call the back-channel address, so its body is limited.
async function formText(request: Request): Promise<string> {
  const chunks: Uint8Array<ArrayBuffer>[] = [];
  let size = 0;
  for await (const chunk of request.body ?? []) {
    size += chunk.byteLength;
    if (size > 1024 * 1024) {
      throw new ZitadelAuthError("token_invalid", {});
    }
    chunks.push(chunk as Uint8Array<ArrayBuffer>);
  }
  return new Blob(chunks).text();
}

const stateName = "zitadel-logout";

/**
 * Logout that the user starts, OpenID Connect RP-Initiated Logout.
 *
 * @example
 * ```ts
 * const redirect = await auth.logout.start(session);
 * ```
 */
export class ZitadelLogout {
  readonly #parts: {
    readonly config: ZitadelAuthConfig;
    readonly services: ZitadelServices;
    readonly metadata: (options?: ZitadelCallOptions) => Promise<ZitadelServerMetadata>;
    readonly keys: (options?: ZitadelCallOptions) => Promise<Pick<ZitadelKeySet, "keys">>;
    readonly algorithms?: readonly ZitadelAlgorithm[] | undefined;
  } & {
    readonly sessions: ZitadelSessions;
    readonly sealer?: ZitadelSealer | undefined;
    readonly tokenClient: ZitadelTokenClient;
    readonly index?: ZitadelSessionIndex | undefined;
    readonly warn?: ((error: unknown) => void) | undefined;
  };

  constructor(
    parts: {
      readonly config: ZitadelAuthConfig;
      readonly services: ZitadelServices;
      readonly metadata: (options?: ZitadelCallOptions) => Promise<ZitadelServerMetadata>;
      readonly keys: (options?: ZitadelCallOptions) => Promise<Pick<ZitadelKeySet, "keys">>;
      readonly algorithms?: readonly ZitadelAlgorithm[] | undefined;
    } & {
      readonly sessions: ZitadelSessions;
      /**
       * Absent with a hosted session, which needs no state of its own.
       */
      readonly sealer?: ZitadelSealer | undefined;
      readonly tokenClient: ZitadelTokenClient;
      readonly index?: ZitadelSessionIndex | undefined;
      readonly warn?: ((error: unknown) => void) | undefined;
    },
  ) {
    this.#parts = parts;
  }

  /**
   * Ends the local session and gives the address of the logout page.
   */
  start(
    request: Request,
    logout: ZitadelLogoutStartOptions = {},
    options?: ZitadelCallOptions,
  ): Promise<ZitadelRedirect> {
    const attributes = {
      [ZitadelAttributes.logoutRevoke]: logout.revokeTokens === true,
      ...server(this.#parts.config.issuer),
    };
    return observe(ZitadelAttributes.spanLogoutStart, attributes, () =>
      this.#start(request, logout, options),
    );
  }

  async #start(
    request: Request,
    logout: ZitadelLogoutStartOptions,
    options?: ZitadelCallOptions,
  ): Promise<ZitadelRedirect> {
    const { config, sessions, tokenClient, services, warn } = this.#parts;
    const { hosted } = sessions;
    // The hosted session ends at ZITADEL, also when its check fails.
    if (hosted !== undefined) {
      const origin = config.redirectUrl ?? hosted.origin(request).href;
      const fallback = config.defaultReturnTo ?? "/";
      return {
        kind: "redirect",
        location: localReturn(logout.returnTo, origin, fallback),
        cookies: await hosted.signOut(request, options),
      };
    }
    const redirectUrl = this.#redirectUrl();
    const returnTo = localReturn(logout.returnTo, redirectUrl, config.defaultReturnTo ?? "/");
    const session = await sessions.load(request, options).catch((error: unknown) => {
      if (ZitadelAuthError.is(error, "renewal_refused")) {
        return undefined;
      }
      throw error;
    });
    if (session === undefined) {
      return { kind: "redirect", location: returnTo, cookies: [] };
    }
    if (logout.revokeTokens) {
      const tokens = [session.tokens, ...session.resourceTokens.values()].flatMap((set) => [
        set.refreshToken,
        set.accessToken,
      ]);
      for (const token of tokens) {
        if (token !== undefined) {
          // The local session ends also when the server refuses or cannot be reached.
          await tokenClient.revoke(token, options).catch((error: unknown) => warn?.(error));
        }
      }
    }
    const cookies = [...(await sessions.end(session, options))];
    // The cookies must be cleared also when the server cannot be asked.
    const metadata = await this.#parts.metadata(options).catch((error: unknown) => {
      warn?.(error);
      return undefined;
    });
    const endSessionEndpoint = metadata?.endSessionEndpoint;
    // A session without an ID token ends with `end`.
    if (endSessionEndpoint === undefined || session.tokens.idToken === undefined) {
      return { kind: "redirect", location: returnTo, cookies };
    }
    const secure = redirectUrl.startsWith("https:");
    const state = randomValue(services.random);
    cookies.push(
      setCookie(
        cookieName(stateName, secure),
        await this.#sealer().seal("logout", `${state}\n${returnTo}`),
        600,
        secure,
      ),
    );
    const location = new URL(endSessionEndpoint);
    const values = {
      client_id: config.clientId,
      id_token_hint: session.tokens.idToken?.reveal(),
      post_logout_redirect_uri: new URL("logout/callback", redirectUrl).href,
      state,
    };
    for (const [name, value] of Object.entries(values)) {
      if (value !== undefined) {
        location.searchParams.set(name, value);
      }
    }
    return { kind: "redirect", location: location.href, cookies };
  }

  /**
   * Checks the state of the return from the server.
   *
   * @throws ZitadelAuthError `callback_invalid`
   */
  async finish(request: Request): Promise<ZitadelRedirect> {
    const redirectUrl = this.#redirectUrl();
    const secure = redirectUrl.startsWith("https:");
    const name = cookieName(stateName, secure);
    const stored = readCookies(request).get(name);
    const plain = stored === undefined ? undefined : await this.#sealer().open("logout", stored);
    const [state, returnTo = ""] = plain?.split("\n") ?? [];
    const found = new URL(request.url).searchParams.get("state");
    if (!state || found === null || !sameState(state, found)) {
      throw new ZitadelAuthError("callback_invalid", {});
    }
    const fallback = this.#parts.config.defaultReturnTo ?? "/";
    return {
      kind: "redirect",
      location: localReturn(returnTo, redirectUrl, fallback),
      cookies: [setCookie(name, "", 0, secure)],
    };
  }

  /**
   * The receiver of back-channel logout messages.
   *
   * @throws ZitadelAuthError `config_invalid` if the sessions cannot be found by user.
   */
  backChannel(): ZitadelLogoutReceiver {
    const { index } = this.#parts;
    if (index === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "sessionSource" });
    }
    return new ZitadelBackChannelReceiver({ ...this.#parts, index });
  }

  #sealer(): ZitadelSealer {
    const { sealer } = this.#parts;
    if (sealer === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "secrets" });
    }
    return sealer;
  }

  #redirectUrl(): string {
    const { redirectUrl } = this.#parts.config;
    if (redirectUrl === undefined) {
      throw new ZitadelAuthError("config_invalid", { field: "redirectUrl" });
    }
    return redirectUrl;
  }
}
