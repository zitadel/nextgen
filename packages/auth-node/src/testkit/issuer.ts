import { isSecureUrl } from "../metadata/metadata.ts";
import type { ZitadelAuthConfig } from "../config/config.ts";
import { ZitadelAccessToken, ZitadelSecret } from "../credential/credential.ts";
import { ZitadelClientId, ZitadelIssuer } from "../identifier/identifier.ts";
import { base64Url, ZitadelJwt, type ZitadelPublicKey, type ZitadelSigner } from "../jose/jose.ts";
import { ZitadelFixedClock, fakeSigner, testSecret, ZitadelFakeUser } from "./fakes.ts";

/**
 * One request that the fake issuer received.
 */
export interface ZitadelFakeRequest {
  readonly url: URL;
  readonly headers: Headers;
  readonly body: URLSearchParams;
}

/**
 * A login server inside the process. It creates valid and broken tokens, and its
 * `fetch` answers discovery, keys, token, introspection and revocation calls.
 *
 * @example
 * ```ts
 * const issuer = await ZitadelFakeIssuer.create();
 * const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch });
 * ```
 */
export class ZitadelFakeIssuer {
  readonly issuer: string;
  readonly clientId: string = "client-1";
  readonly clock: ZitadelFixedClock;
  /**
   * Every call, in order.
   */
  readonly requests: ZitadelFakeRequest[] = [];
  /**
   * Claims of the next ID and access tokens.
   */
  claims: Record<string, unknown> = {
    sub: "user-1",
    auth_time: 1_767_225_600,
    sid: "server-session-1",
  };
  /**
   * The nonce of the next ID token.
   */
  nonce: string | undefined;
  /**
   * Replaces the answer of one path, such as `/token`.
   */
  readonly answers: Map<string, () => Response> = new Map();
  readonly #signer: ZitadelSigner;
  #count = 0;
  readonly #codes = new Map<string, string>();
  /**
   * The tokens that were revoked.
   */
  readonly revoked: string[] = [];

  protected constructor(
    signer: ZitadelSigner,
    issuer = "https://issuer.example.com",
    clock: ZitadelFixedClock = new ZitadelFixedClock(),
  ) {
    this.clock = clock;
    this.#signer = signer;
    this.issuer = issuer;
  }

  static async create(): Promise<ZitadelFakeIssuer> {
    return new ZitadelFakeIssuer(await fakeSigner());
  }

  /**
   * Settings of web login against this issuer.
   */
  config(overrides: Partial<ZitadelAuthConfig> = {}): ZitadelAuthConfig {
    return {
      issuer: ZitadelIssuer.from(this.issuer),
      clientId: ZitadelClientId.from(this.clientId),
      redirectUrl: "https://app.example.com/auth/callback",
      secrets: [ZitadelSecret.from(testSecret)],
      lifetime: { idleSeconds: 3600, maxSeconds: 86_400 },
      ...overrides,
    };
  }

  publicKey(): ZitadelPublicKey {
    return this.#signer.publicKey();
  }

  /**
   * Sets the user of the next login.
   */
  logIn(user: ZitadelFakeUser): void {
    this.claims = user.claims();
  }

  /**
   * An access token of a service account.
   */
  serviceToken(clientId: string, audience: string): Promise<string> {
    return this.token(
      {
        sub: clientId,
        client_id: clientId,
        aud: [audience],
        jti: crypto.randomUUID(),
        auth_time: undefined,
        sid: undefined,
      },
      { typ: "at+jwt" },
    );
  }

  /**
   * A back-channel logout token for one user, one session, or both.
   */
  logoutToken(who: { readonly userId?: string; readonly sessionId?: string }): Promise<string> {
    return this.token(
      {
        sub: who.userId,
        sid: who.sessionId,
        jti: crypto.randomUUID(),
        auth_time: undefined,
        events: { "http://schemas.openid.net/event/backchannel-logout": {} },
      },
      { typ: "logout+jwt" },
    );
  }

  /**
   * A signed token. A claim that is set to `undefined` is left out.
   */
  async token(
    subject: ZitadelFakeUser | Record<string, unknown> = {},
    options: Record<string, unknown> = { typ: "at+jwt" },
  ): Promise<string> {
    const user = subject instanceof ZitadelFakeUser;
    const claims = user ? { ...subject.claims(), aud: [options.audience] } : subject;
    const header = user ? { typ: "at+jwt" } : options;
    const now = Math.floor(this.clock.now().getTime() / 1000);
    return new ZitadelJwt().sign(
      {
        iss: this.issuer,
        aud: [this.clientId],
        iat: now,
        exp: now + 300,
        ...this.claims,
        ...claims,
      },
      this.#signer,
      header,
    );
  }

  readonly fetch: typeof fetch = async (input, init) => {
    const request = new Request(input, init);
    const url = new URL(request.url);
    const body = new URLSearchParams(request.method === "POST" ? await request.text() : "");
    this.requests.push({ url, headers: request.headers, body });
    const override = this.answers.get(url.pathname);
    if (override !== undefined) {
      return override();
    }
    switch (url.pathname) {
      case "/.well-known/openid-configuration":
        return Response.json({
          issuer: this.issuer,
          authorization_endpoint: `${this.issuer}/authorize`,
          token_endpoint: `${this.issuer}/token`,
          jwks_uri: `${this.issuer}/keys`,
          introspection_endpoint: `${this.issuer}/introspect`,
          revocation_endpoint: `${this.issuer}/revoke`,
          end_session_endpoint: `${this.issuer}/logout`,
          code_challenge_methods_supported: ["S256"],
        });
      // For a browser: it logs the user in at once and sends a code back.
      case "/authorize": {
        // Only to an application on https, or on the own machine.
        const target = url.searchParams.get("redirect_uri") ?? "";
        const back = isSecureUrl(target) ? new URL(target) : undefined;
        if (back === undefined || back.username || back.password || target.includes("#")) {
          return Response.json({ error: "invalid_request" }, { status: 400 });
        }
        const code = crypto.randomUUID();
        this.#codes.set(code, url.searchParams.get("nonce") ?? "");
        back.searchParams.set("code", code);
        back.searchParams.set("state", url.searchParams.get("state") ?? "");
        return new Response(null, { status: 302, headers: { location: back.href } });
      }
      case "/keys": {
        const key = this.publicKey();
        return Response.json({ keys: [{ ...key.jwk, kid: key.keyId, alg: key.algorithm }] });
      }
      case "/token": {
        const grant = body.get("grant_type");
        const service = grant === "client_credentials" || grant?.endsWith(":jwt-bearer") === true;
        const nonce = this.#codes.get(body.get("code") ?? "") ?? this.nonce;
        this.#codes.delete(body.get("code") ?? "");
        this.#count += 1;
        return Response.json({
          access_token: service
            ? await this.serviceToken(this.clientId, body.get("resource") ?? this.clientId)
            : await this.token({
                jti: `${this.#count}`,
                ...(body.has("resource") && { aud: body.getAll("resource") }),
              }),
          id_token: await this.token({ aud: this.clientId, nonce }, { typ: "JWT" }),
          refresh_token: `refresh-${this.#count}`,
          token_type: "Bearer",
          expires_in: 300,
        });
      }
      case "/introspect": {
        // Only a token that this server signed, and that has not expired, is active.
        const claims = await new ZitadelJwt({ clock: this.clock })
          .verify(body.get("token") ?? "", () => [this.publicKey()], {})
          .catch(() => undefined);
        return Response.json(
          claims === undefined ? { active: false } : { ...claims, active: true },
        );
      }
      case "/revoke":
        this.revoked.push(body.get("token") ?? "");
        return new Response(null, { status: 200 });
      default:
        return new Response(null, { status: 404 });
    }
  };
}

/**
 * A random opaque value, for tests that need a token that is not a JWT.
 *
 * @example
 * ```ts
 * const token = fakeOpaqueToken();
 * ```
 */
export function fakeOpaqueToken(): ZitadelAccessToken {
  return ZitadelAccessToken.from(base64Url(crypto.getRandomValues(new Uint8Array(24))));
}
