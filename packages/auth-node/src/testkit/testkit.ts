import type { ZitadelAuthConfig } from "../config/config.ts";
import { ZitadelAccessToken, ZitadelSealer, ZitadelSecret } from "../credential/credential.ts";
import {
  ZitadelClientId,
  ZitadelIssuer,
  type ZitadelRole,
  type ZitadelScope,
  type ZitadelSessionId,
  type ZitadelTeamId,
  type ZitadelUserId,
} from "../identifier/identifiers.ts";
import { base64Url, ZitadelJwt, type ZitadelPublicKey, type ZitadelSigner } from "../jose/jose.ts";
import type { ZitadelClock } from "../port/port.ts";
import {
  ZitadelCookieSession,
  ZitadelUserSession,
  type ZitadelUserSessionFields,
} from "../session/session.ts";

/**
 * A clock that the test moves.
 *
 * @example
 * ```ts
 * const clock = new ZitadelFixedClock();
 * ```
 */
export class ZitadelFixedClock implements ZitadelClock {
  #time: number;

  constructor(start: Date = new Date("2026-01-01T00:00:00Z")) {
    this.#time = start.getTime();
  }

  now(): Date {
    return new Date(this.#time);
  }

  advance(seconds: number): void {
    this.#time += seconds * 1000;
  }
}

/**
 * A logged-in user without a server, for tests of handlers.
 *
 * @example
 * ```ts
 * const session = fakeUser();
 * ```
 */
export function fakeUser(
  overrides: Partial<ZitadelUserSessionFields> & { readonly clock?: ZitadelClock | undefined } = {},
): ZitadelUserSession {
  const { clock, ...fields } = overrides;
  const now = clock?.now() ?? new Date();
  return new ZitadelUserSession(
    {
      id: "session-1" as ZitadelSessionId,
      userId: "user-1" as ZitadelUserId,
      tokens: {
        accessToken: ZitadelAccessToken.from("fake-access-token"),
        expiresAt: new Date(now.getTime() + 3_600_000),
        scopes: [],
      },
      createdAt: now,
      lastUsed: now,
      ...fields,
    },
    { clock },
  );
}

class EcSigner implements ZitadelSigner {
  readonly #key: CryptoKey;
  readonly #public: ZitadelPublicKey;

  constructor(key: CryptoKey, publicKey: ZitadelPublicKey) {
    this.#key = key;
    this.#public = publicKey;
  }

  async sign(data: Uint8Array): Promise<Uint8Array> {
    const algorithm = { name: "ECDSA", hash: "SHA-256" };
    return new Uint8Array(
      await crypto.subtle.sign(algorithm, this.#key, data as Uint8Array<ArrayBuffer>),
    );
  }

  publicKey(): ZitadelPublicKey {
    return this.#public;
  }
}

/**
 * A fresh ES256 signer.
 *
 * @example
 * ```ts
 * const signer = await fakeSigner();
 * ```
 */
export async function fakeSigner(keyId = "key-1"): Promise<ZitadelSigner> {
  const pair = (await crypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, true, [
    "sign",
    "verify",
  ])) as CryptoKeyPair;
  const jwk = await crypto.subtle.exportKey("jwk", pair.publicKey);
  return new EcSigner(pair.privateKey, { jwk, algorithm: "ES256", keyId: keyId as never });
}

const testSecret = "0123456789abcdef0123456789abcdef";

/**
 * A logged-in user without a server.
 *
 * @example
 * ```ts
 * const ada = ZitadelFakeUser.named("ada").withRole(ZitadelRole.from("admin"));
 * const response = await handler(await ada.request("GET", "/admin"));
 * ```
 */
export class ZitadelFakeUser {
  readonly name: string;
  readonly #roles: readonly ZitadelRole[];
  readonly #scopes: readonly ZitadelScope[];
  readonly #team: ZitadelTeamId | undefined;
  readonly #service: boolean;
  readonly #mfa: boolean;

  private constructor(fields: {
    readonly name: string;
    readonly roles?: readonly ZitadelRole[];
    readonly scopes?: readonly ZitadelScope[];
    readonly team?: ZitadelTeamId | undefined;
    readonly service?: boolean;
    readonly mfa?: boolean;
  }) {
    this.name = fields.name;
    this.#roles = fields.roles ?? [];
    this.#scopes = fields.scopes ?? [];
    this.#team = fields.team;
    this.#service = fields.service ?? false;
    this.#mfa = fields.mfa ?? false;
  }

  static named(name: string): ZitadelFakeUser {
    return new ZitadelFakeUser({ name });
  }

  withRole(role: ZitadelRole): ZitadelFakeUser {
    return this.#copy({ roles: [...this.#roles, role] });
  }

  inTeam(team: ZitadelTeamId): ZitadelFakeUser {
    return this.#copy({ team });
  }

  withScope(scope: ZitadelScope): ZitadelFakeUser {
    return this.#copy({ scopes: [...this.#scopes, scope] });
  }

  withMfa(): ZitadelFakeUser {
    return this.#copy({ mfa: true });
  }

  asService(): ZitadelFakeUser {
    return this.#copy({ service: true });
  }

  /**
   * The claims of a token of this user. A role belongs to the team of the user.
   */
  claims(): Record<string, unknown> {
    const team = this.#team ?? "team-1";
    return {
      sub: this.name,
      ...(this.#service
        ? { client_id: this.name, auth_time: undefined, sid: undefined }
        : { auth_time: 1_767_225_600, sid: `session-of-${this.name}` }),
      ...(this.#mfa && { amr: ["mfa"] }),
      ...(this.#scopes.length > 0 && { scope: this.#scopes.join(" ") }),
      "urn:zitadel:iam:user:resourceowner:id": team,
      "urn:zitadel:iam:org:project:roles": Object.fromEntries(
        this.#roles.map((role) => [role.value, { [team]: "example.com" }]),
      ),
    };
  }

  /**
   * A request that carries the session of this user, sealed with the test
   * secret. A service has no session.
   */
  async request(
    method: string,
    path: string,
    clock: ZitadelClock = new ZitadelFixedClock(),
  ): Promise<Request> {
    const lifetime = { idleSeconds: 3600, maxSeconds: 86_400 };
    const sealer = new ZitadelSealer([ZitadelSecret.from(testSecret)]);
    const source = new ZitadelCookieSession({ sealer, lifetime, clock });
    const cookies = await source.save(
      fakeUser({
        clock,
        userId: this.name as ZitadelUserId,
        team: (this.#team ?? "team-1") as ZitadelTeamId,
        claims: this.claims(),
      }),
    );
    const cookie = cookies.map((one) => one.split(";")[0]).join("; ");
    return new Request(new URL(path, "https://app.example.com"), { method, headers: { cookie } });
  }

  #copy(change: {
    readonly roles?: readonly ZitadelRole[];
    readonly scopes?: readonly ZitadelScope[];
    readonly team?: ZitadelTeamId;
    readonly service?: boolean;
    readonly mfa?: boolean;
  }): ZitadelFakeUser {
    return new ZitadelFakeUser({
      name: this.name,
      roles: this.#roles,
      scopes: this.#scopes,
      team: this.#team,
      service: this.#service,
      mfa: this.#mfa,
      ...change,
    });
  }
}

/**
 * The bytes that it gives are known. It is not safe, and exists only in the test kit.
 *
 * @example
 * ```ts
 * const random = new ZitadelFixedRandom(new Uint8Array([1, 2, 3]));
 * ```
 */
export class ZitadelFixedRandom {
  readonly #bytes: Uint8Array;

  constructor(bytes: Uint8Array) {
    this.#bytes = bytes;
  }

  getRandomValues<T extends ArrayBufferView>(target: T): T {
    const view = new Uint8Array(target.buffer, target.byteOffset, target.byteLength);
    for (let index = 0; index < view.length; index++) {
      view[index] = this.#bytes[index % this.#bytes.length] as number;
    }
    return target;
  }
}

/**
 * Sends each call to its real `fetch`, and can break the next calls.
 *
 * @example
 * ```ts
 * const transport = new ZitadelScriptedTransport(issuer.fetch);
 * transport.failNext(2);
 * ```
 */
export class ZitadelScriptedTransport {
  /**
   * Every request, in order.
   */
  readonly calls: Request[] = [];
  readonly #send: typeof globalThis.fetch;
  #failures = 0;

  constructor(send: typeof globalThis.fetch = globalThis.fetch) {
    this.#send = send;
  }

  failNext(count: number): void {
    this.#failures = count;
  }

  readonly fetch: typeof globalThis.fetch = async (input, init) => {
    const request = new Request(input, init);
    this.calls.push(request.clone());
    if (this.#failures > 0) {
      this.#failures -= 1;
      throw new TypeError("scripted network failure");
    }
    return this.#send(request);
  };
}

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
        const back = new URL(url.searchParams.get("redirect_uri") ?? "");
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
