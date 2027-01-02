import { ZitadelAccessToken, ZitadelSealer, ZitadelSecret } from "../credential/credential.ts";
import type {
  ZitadelRole,
  ZitadelScope,
  ZitadelSessionId,
  ZitadelTeamId,
  ZitadelUserId,
} from "../identifier/identifier.ts";
import type { ZitadelPublicKey, ZitadelSigner } from "../jose/jose.ts";
import type { ZitadelClock } from "../port/port.ts";
import { ZitadelUserSession, type ZitadelUserSessionFields } from "../session/session.ts";
import { ZitadelCookieSession } from "../session/sources.ts";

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

export const testSecret = "0123456789abcdef0123456789abcdef";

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
   * The claims of a token of this user, in the form of Nextgen and of Zitadel v4. A role
   * belongs to the team of the user.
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
      team_id: team,
      roles: this.#roles.map((role) => role.value),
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
