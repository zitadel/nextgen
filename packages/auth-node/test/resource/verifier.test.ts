import { constants, createHmac, generateKeyPairSync, sign, type KeyObject } from "node:crypto";
import { ZitadelV4Dialect } from "../../src/dialect/dialect.ts";
import { ZitadelAccessToken } from "../../src/credential/credential.ts";
import { ZitadelKeySet } from "../../src/jose/keyset.ts";
import { createServices } from "../../src/port/port.ts";
import { ZitadelLocalVerifier, ZitadelRemoteVerifier } from "../../src/resource/verifier.ts";
import { ZitadelAuth } from "../../src/auth.ts";
import { wrap } from "../../src/guard/guard.ts";
import { ZitadelAudience } from "../../src/identifier/identifier.ts";
import type { ZitadelProtectedResourceOptions } from "../../src/resource/resource.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/issuer.ts";

const address = "https://orders.example.com" as never;

async function setup(options: ZitadelProtectedResourceOptions = {}) {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
  const resource = auth.resource(address, {
    audiences: [ZitadelAudience.from(issuer.clientId)],
    ...options,
  });
  const handler = wrap(
    resource.guard(),
    async (_request, { principal }) => new Response(principal?.id),
  );
  const call = (authorization?: string, url = "https://orders.example.com/") =>
    handler(new Request(url, { headers: authorization === undefined ? {} : { authorization } }));
  const bearer = async (claims = {}, header?: Record<string, unknown>) =>
    `Bearer ${await issuer.token(claims, header)}`;
  return { issuer, auth, resource, call, bearer };
}

const rsaPair = generateKeyPairSync("rsa", { modulusLength: 2048 });
const ecPair = generateKeyPairSync("ec", { namedCurve: "P-256" });
const strictPair = generateKeyPairSync("ec", { namedCurve: "P-256" });
const pssPair = generateKeyPairSync("rsa", { modulusLength: 2048 });
const otherPair = generateKeyPairSync("rsa", { modulusLength: 2048 });
const signingKeys: Record<string, KeyObject> = {
  "rsa-1": rsaPair.privateKey,
  "ec-1": ecPair.privateKey,
  "ec-strict": strictPair.privateKey,
  "rsa-pss": pssPair.privateKey,
};

function publicMembers(key: KeyObject): Record<string, string> {
  return key.export({ format: "jwk" }) as Record<string, string>;
}

function jws(
  header: string,
  claims: string | Buffer,
  how: { key?: KeyObject; signature?: string | ((input: string) => string) } = {},
): string {
  const input = [header, claims].map((part) => Buffer.from(part).toString("base64url")).join(".");
  if (typeof how.signature === "string") {
    return `${input}.${how.signature}`;
  }
  if (how.signature !== undefined) {
    return `${input}.${how.signature(input)}`;
  }
  const { alg, ALG, kid } = JSON.parse(header) as Record<string, string>;
  const key = how.key ?? (signingKeys[kid ?? ""] as KeyObject);
  const signature = sign("sha256", Buffer.from(input), {
    key,
    dsaEncoding: "ieee-p1363",
    ...((alg ?? ALG) === "PS256" && { padding: constants.RSA_PKCS1_PSS_PADDING, saltLength: 32 }),
  });
  return `${input}.${signature.toString("base64url")}`;
}

function withClaims(token: string, claims: string): string {
  const [header, , signature] = token.split(".");
  return `${header}.${Buffer.from(claims).toString("base64url")}.${signature}`;
}

function unusedBitsSet(token: string): string {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";
  return `${token.slice(0, -1)}${alphabet[alphabet.indexOf(token.slice(-1)) + 1]}`;
}

function hmacWithPublicKey(input: string): string {
  const secret = rsaPair.publicKey.export({ type: "spki", format: "pem" });
  return createHmac("sha256", secret).update(input).digest("base64url");
}

const file = {
  audience: "https://api.example.com",
  cases: [
    {
      name: "RS256",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: null,
    },
    {
      name: "ES256",
      token: jws(
        '{"alg":"ES256","kid":"ec-1","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: null,
    },
    {
      name: "v4 type JWT",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"JWT"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: null,
    },
    {
      name: "expired",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1799996400,"iat":1799992800,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: "token_expired",
    },
    {
      name: "not yet valid",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","nbf":1800003600,"sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "changed claims",
      token: withClaims(
        jws(
          '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}',
          '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
        ),
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"eve"}',
      ),
      error: "token_invalid",
    },
    {
      name: "wrong key",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
        { key: otherPair.privateKey },
      ),
      error: "token_invalid",
    },
    {
      name: "wrong issuer",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://evil.example.com","jti":"j1","sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "wrong audience",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}',
        '{"aud":"https://other.example.com","client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "ID token",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"JWT"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","nonce":"n","sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "logout token",
      token: jws(
        '{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "no algorithm",
      token: jws(
        '{"alg":"none","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
        { signature: "" },
      ),
      error: "token_invalid",
    },
    {
      name: "public key as HMAC secret",
      token: jws(
        '{"alg":"HS256","kid":"rsa-1","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
        { signature: hmacWithPublicKey },
      ),
      error: "token_invalid",
    },
    {
      name: "not a token",
      token: "abc",
      error: "token_invalid",
    },
    {
      name: "strict baseline",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: null,
    },
    {
      name: "crit that is null",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt","crit":null}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "alg in upper case",
      token: jws(
        '{"kid":"ec-strict","typ":"at+jwt","ALG":"ES256"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "padded signature",
      token: `${jws('{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}')}==`,
      error: "token_invalid",
    },
    {
      name: "line break in the signature",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ).replace(/.{4}$/, "\n$&"),
      error: "token_invalid",
    },
    {
      name: "unused bits set in the signature",
      token: unusedBitsSet(
        jws(
          '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}',
          '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
        ),
      ),
      error: "token_invalid",
    },
    {
      name: "nbf that is a string",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","nbf":"1"}',
      ),
      error: "token_invalid",
    },
    {
      name: "iat that is a string",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":"1","iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "four parts",
      token: `${jws('{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}', '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}')}.AAAA`,
      error: "token_invalid",
    },
    {
      name: "nbf that is null",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","nbf":null}',
      ),
      error: "token_invalid",
    },
    {
      name: "expired and wrong audience",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}',
        '{"aud":["https://other.example.com"],"client_id":"app","exp":1799996400,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: "token_expired",
    },
    {
      name: "typ that is a number",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":5}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "typ that is a list",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":["at+jwt"]}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "empty kid",
      token: jws(
        '{"alg":"ES256","kid":"","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
        { key: strictPair.privateKey },
      ),
      error: "token_invalid",
    },
    {
      name: "empty token ID",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":"JWT"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"","sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "PS256",
      token: jws(
        '{"alg":"PS256","kid":"rsa-pss","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: null,
    },
    {
      name: "exp that is too large",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1e+300,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "nbf that is too large",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}',
        '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","nbf":10000000000000000000}',
      ),
      error: "token_invalid",
    },
    {
      name: "byte order mark before the claims",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}',
        '\uFEFF{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada"}',
      ),
      error: "token_invalid",
    },
    {
      name: "claims that are not UTF-8",
      token: jws(
        '{"alg":"ES256","kid":"ec-strict","typ":"at+jwt"}',
        Buffer.from(
          '{"aud":["https://api.example.com"],"client_id":"app","exp":1800003600,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"j1","sub":"ada","x":"ÿ"}',
          "latin1",
        ),
      ),
      error: "token_invalid",
    },
  ],
  issuer: "https://zitadel.example.com",
  jwks: {
    keys: [
      {
        ...publicMembers(rsaPair.publicKey),
        use: "sig",
        kid: "rsa-1",
        alg: "RS256",
      },
      {
        ...publicMembers(ecPair.publicKey),
        use: "sig",
        kid: "ec-1",
        alg: "ES256",
      },
      {
        ...publicMembers(strictPair.publicKey),
        kid: "ec-strict",
        alg: "ES256",
        use: "sig",
      },
      {
        ...publicMembers(pssPair.publicKey),
        kid: "rsa-pss",
        alg: "PS256",
        use: "sig",
      },
    ],
  },
  now: 1800000000,
} as {
  issuer: string;
  audience: string;
  now: number;
  jwks: unknown;
  cases: { name: string; token: string; error: string | null }[];
};

describe("IntrospectionNeedsExpiryIssuerAndStart", () => {
  it.each([
    ["without exp", { exp: undefined }],
    ["that is not valid yet", { nbf: 4_000_000_000 }],
  ])("refuses a token %s", async (_name, claims) => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const audience = ZitadelAudience.from(issuer.clientId);
    issuer.answers.set("/introspect", () =>
      Response.json({
        active: true,
        iss: issuer.issuer,
        aud: issuer.clientId,
        sub: "u",
        exp: Math.floor(issuer.clock.now().getTime() / 1000) + 600,
        ...claims,
      }),
    );
    await expect(
      new ZitadelRemoteVerifier(auth.tokenClient).verify(ZitadelAccessToken.from("opaque"), {
        issuer: issuer.issuer as never,
        audiences: [audience],
      }),
    ).rejects.toMatchObject({ code: "token_invalid" });
  });

  it("refuses a refresh token that introspection calls active", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    issuer.answers.set("/introspect", () =>
      Response.json({
        active: true,
        token_type: "refresh_token",
        iss: issuer.issuer,
        aud: issuer.clientId,
        sub: "u",
        exp: Math.floor(issuer.clock.now().getTime() / 1000) + 600,
      }),
    );
    await expect(
      new ZitadelRemoteVerifier(auth.tokenClient).verify(ZitadelAccessToken.from("opaque"), {
        issuer: issuer.issuer as never,
        audiences: [ZitadelAudience.from(issuer.clientId)],
      }),
    ).rejects.toMatchObject({ code: "token_invalid" });
  });

  it("refuses a token without an issuer", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    issuer.answers.set("/introspect", () =>
      Response.json({
        active: true,
        aud: issuer.clientId,
        sub: "u",
        exp: Math.floor(issuer.clock.now().getTime() / 1000) + 600,
      }),
    );
    await expect(
      new ZitadelRemoteVerifier(auth.tokenClient).verify(ZitadelAccessToken.from("opaque"), {
        issuer: issuer.issuer as never,
        audiences: [ZitadelAudience.from(issuer.clientId)],
      }),
    ).rejects.toMatchObject({ code: "token_invalid" });
  });
});

describe("IntrospectionRefusesInactive", () => {
  it("keeps a positive answer for the given time", async () => {
    const { issuer, auth } = await setup();
    issuer.answers.set("/introspect", () =>
      Response.json({
        active: true,
        iss: issuer.issuer,
        aud: [issuer.clientId],
        sub: "u",
        amr: ["pwd"],
        exp: Math.floor(issuer.clock.now().getTime() / 1000) + 600,
      }),
    );
    const verifier = new ZitadelRemoteVerifier(auth.tokenClient, { cacheForSeconds: 30 });
    const want = {
      issuer: issuer.issuer as never,
      audiences: [issuer.clientId as never] as [never],
    };
    const token = { reveal: () => "opaque" } as never;
    await verifier.verify(token, want);
    await verifier.verify(token, want);
    expect(issuer.requests.filter((one) => one.url.pathname === "/introspect")).toHaveLength(1);
  });

  it.each([
    ["names no type", {}],
    ["names another type", { token_type: "Bearer" }],
  ])(
    "refuses a token for a resource that expects a type when the answer %s",
    async (_name, extra) => {
      const { issuer, auth } = await setup();
      issuer.answers.set("/introspect", () =>
        Response.json({
          active: true,
          iss: issuer.issuer,
          aud: [issuer.clientId],
          sub: "u",
          exp: Math.floor(issuer.clock.now().getTime() / 1000) + 600,
          ...extra,
        }),
      );
      const want = {
        issuer: issuer.issuer as never,
        audiences: [issuer.clientId as never] as [never],
        tokenType: "at+jwt",
      };
      await expect(
        new ZitadelRemoteVerifier(auth.tokenClient).verify(
          { reveal: () => "o" } as never,
          want as never,
        ),
      ).rejects.toMatchObject({ code: "token_invalid" });
    },
  );

  it("accepts a token whose answer names the type that the resource expects", async () => {
    const { issuer, auth } = await setup();
    issuer.answers.set("/introspect", () =>
      Response.json({
        active: true,
        token_type: "at+jwt",
        iss: issuer.issuer,
        aud: [issuer.clientId],
        sub: "u",
        exp: Math.floor(issuer.clock.now().getTime() / 1000) + 600,
      }),
    );
    const want = {
      issuer: issuer.issuer as never,
      audiences: [issuer.clientId as never] as [never],
      tokenType: "at+jwt",
    };
    await expect(
      new ZitadelRemoteVerifier(auth.tokenClient).verify(
        { reveal: () => "o" } as never,
        want as never,
      ),
    ).resolves.toBeDefined();
  });

  it("refuses an inactive token", async () => {
    const { issuer, auth } = await setup();
    issuer.answers.set("/introspect", () => Response.json({ active: false }));
    const want = { issuer: issuer.issuer as never, audiences: ["a" as never] as [never] };
    await expect(
      auth.tokenVerifier.verify({ reveal: () => "o" } as never, want),
    ).rejects.toMatchObject({
      code: "token_invalid",
    });
  });
});

describe("JWTVectors", () => {
  it.each(file.cases)("$name", async ({ token, error }) => {
    const clock = { now: () => new Date(file.now * 1000) };
    const services = createServices({ clock, fetch: async () => Response.json(file.jwks) });
    const set = new ZitadelKeySet(`${file.issuer}/keys`, services);
    const verifier = new ZitadelLocalVerifier({
      keys: async () => set,
      dialect: new ZitadelV4Dialect(),
      clock,
    });
    const code = await verifier
      .verify(ZitadelAccessToken.from(token), {
        issuer: file.issuer as never,
        audiences: [file.audience as never],
      })
      .then(
        () => null,
        (cause: { code: string }) => cause.code,
      );
    expect(code).toBe(error);
  });
});
