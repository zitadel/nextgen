/**
 * Helpers the unit tests share: a signing key, and a fake Zitadel that
 * answers the issuer metadata, JWKS, token and decision endpoints.
 */
export const ISSUER = "http://shop.test/__nextgen/oauth/proj_1";
export const RESOURCE = "http://shop.test/mcp";
export const API = "http://zitadel.test/api/v1";
/** The project's back-channel issuer: where the JWKS is, and what a client credentials token names. */
export const BACK_CHANNEL = "http://zitadel.test/oauth/proj_1";
/** Where the issuer's metadata is served (RFC 8414 §3.1). */
export const ISSUER_METADATA =
  "http://shop.test/.well-known/oauth-authorization-server/__nextgen/oauth/proj_1";

const encode = (value: unknown): string =>
  Buffer.from(typeof value === "string" ? value : JSON.stringify(value)).toString("base64url");

export interface Signer {
  readonly jwks: { keys: JsonWebKey[] };
  sign(claims: Record<string, unknown>, header?: Record<string, unknown>): Promise<string>;
}

export async function signer(): Promise<Signer> {
  const pair = (await crypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, true, [
    "sign",
    "verify",
  ])) as CryptoKeyPair;
  const publicJwk = {
    ...(await crypto.subtle.exportKey("jwk", pair.publicKey)),
    kid: "k1",
    alg: "ES256",
  };
  return {
    jwks: { keys: [publicJwk] },
    async sign(claims, header = {}) {
      const head = encode({ alg: "ES256", kid: "k1", typ: "at+jwt", ...header });
      const body = encode(claims);
      const signature = await crypto.subtle.sign(
        { name: "ECDSA", hash: "SHA-256" },
        pair.privateKey,
        new TextEncoder().encode(`${head}.${body}`),
      );
      return `${head}.${body}.${Buffer.from(signature).toString("base64url")}`;
    },
  };
}

export const claims = (overrides: Record<string, unknown> = {}): Record<string, unknown> => ({
  iss: ISSUER,
  sub: "user_1",
  aud: RESOURCE,
  client_id: "client_web",
  scope: "orders.read refunds.write",
  exp: Math.floor(Date.now() / 1000) + 300,
  iat: Math.floor(Date.now() / 1000),
  jti: "jti_1",
  ...overrides,
});

export interface Call {
  readonly method: string;
  readonly url: string;
  readonly headers: Headers;
  readonly body: string;
}

/** A fetch that records each call and answers from `routes`, keyed `METHOD url`. */
export function fakeFetch(routes: Record<string, (call: Call) => Response | Promise<Response>>): {
  readonly fetch: typeof fetch;
  readonly calls: Call[];
} {
  const calls: Call[] = [];
  const doFetch = (async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input instanceof Request ? input.url : input);
    const call: Call = {
      method: init?.method ?? "GET",
      url,
      headers: new Headers(init?.headers),
      body: typeof init?.body === "string" ? init.body : "",
    };
    calls.push(call);
    const route = routes[`${call.method} ${url.split("?")[0]}`];
    if (route === undefined) {
      return new Response(`no route ${call.method} ${url}`, { status: 599 });
    }
    return route(call);
  }) as typeof fetch;
  return { fetch: doFetch, calls };
}
