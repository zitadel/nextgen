import { createServices } from "../../src/port/port.ts";
import { readFileSync } from "node:fs";
import { generateKeyPairSync } from "node:crypto";
import { CompactEncrypt, exportPKCS8, generateKeyPair } from "jose";
import {
  base64Url,
  fromBase64Url,
  ZitadelJwt,
  ZitadelKeyFileSigner,
  ZitadelKeySet,
  ZitadelPemDecrypter,
  ZitadelPemSigner,
  ZitadelStandardAlgorithms,
  ZitadelThumbprint,
} from "../../src/jose/jose.ts";
import { ZitadelFixedClock, fakeSigner } from "../../src/testkit/testkit.ts";

const clock = new ZitadelFixedClock();
const now = () => Math.floor(clock.now().getTime() / 1000);
const jwt = new ZitadelJwt({ clock });

async function signed(claims: Record<string, unknown>, header: Record<string, unknown> = {}) {
  const signer = await fakeSigner();
  const token = await jwt.sign(claims, signer, header);
  return { token, keys: () => [signer.publicKey()] };
}

describe("base64url", () => {
  it("round trips and refuses other text", () => {
    const bytes = new Uint8Array([251, 255, 254]);
    expect(base64Url(bytes)).toBe("-__-");
    expect(fromBase64Url("-__-")).toEqual(bytes);
    expect(() => fromBase64Url("a+b=")).toThrow("not base64url");
  });
});

describe("ZitadelJwt", () => {
  it("accepts a valid token", async () => {
    const { token, keys } = await signed(
      { iss: "i", aud: "a", exp: now() + 10 },
      { typ: "at+jwt" },
    );
    await expect(
      jwt.verify(token, keys, { issuer: "i", audiences: ["a"], types: ["application/at+jwt"] }),
    ).resolves.toMatchObject({ iss: "i" });
  });

  it.each([
    ["expired", { exp: -100 }, {}, "token_expired"],
    ["without expiry", {}, {}, "token_invalid"],
    ["not yet valid", { exp: 100, nbf: 100 }, {}, "token_invalid"],
    ["of another issuer", { exp: 100, iss: "x" }, { issuer: "i" }, "token_invalid"],
    ["of another audience", { exp: 100, aud: ["x"] }, { audiences: ["a"] }, "token_invalid"],
    ["of another type", { exp: 100 }, { types: ["at+jwt"] }, "token_invalid"],
  ])("refuses a token %s", async (_name, claims, want, code) => {
    const times = claims as { exp?: number; nbf?: number };
    const { token, keys } = await signed({
      ...claims,
      ...(times.exp !== undefined && { exp: now() + times.exp }),
      ...(times.nbf !== undefined && { nbf: now() + times.nbf }),
    });
    await expect(jwt.verify(token, keys, want)).rejects.toMatchObject({ code });
  });

  it("refuses a changed token, another key, none and crit", async () => {
    const { token, keys } = await signed({ exp: now() + 10 });
    const [head, , signature] = token.split(".");
    const changed = `${head}.${base64Url(JSON.stringify({ exp: now() + 99 }))}.${signature}`;
    const none = `${base64Url('{"alg":"none"}')}.${base64Url("{}")}.`;
    const other = await signed({ exp: now() + 10 });
    const crit = await signed({ exp: now() + 10 }, { crit: ["x"] });
    for (const bad of [changed, none, other.token, "a.b", "!.!.!"]) {
      await expect(jwt.verify(bad, keys)).rejects.toMatchObject({ code: "token_invalid" });
    }
    await expect(jwt.verify(crit.token, crit.keys)).rejects.toMatchObject({
      code: "token_invalid",
    });
  });

  it("tells a JWT from an opaque token", () => {
    expect(ZitadelJwt.looksLike("a.b.c")).toBe(true);
    expect(ZitadelJwt.looksLike("abc")).toBe(false);
    expect(() => ZitadelJwt.peek("abc")).toThrow("token_invalid");
  });
});

describe("ZitadelStandardAlgorithms", () => {
  it("lists only asymmetric algorithms", () => {
    expect(ZitadelStandardAlgorithms.map((one) => one.name)).toEqual([
      "RS256",
      "PS256",
      "ES256",
      "ES384",
      "EdDSA",
    ]);
  });
});

describe("ZitadelPemSigner", () => {
  it("signs with a PEM key and shows only the public key", async () => {
    const pair = await generateKeyPair("ES256", { extractable: true });
    const signer = new ZitadelPemSigner(await exportPKCS8(pair.privateKey), { algorithm: "ES256" });
    expect(() => signer.publicKey()).toThrow("config_invalid");
    const token = await jwt.sign({ exp: now() + 10 }, signer);
    expect(signer.publicKey().jwk).not.toHaveProperty("d");
    await expect(jwt.verify(token, () => [signer.publicKey()])).resolves.toBeDefined();
  });

  it("refuses what is not a private key", () => {
    expect(() => new ZitadelPemSigner("hello")).toThrow("config_invalid (signer)");
  });
});

describe("ZitadelKeyFileSigner", () => {
  it("reads a ZITADEL key file with a PKCS#1 key", async () => {
    const { generateKeyPairSync } = await import("node:crypto");
    const { privateKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
    const key = privateKey.export({ type: "pkcs1", format: "pem" });
    const signer = new ZitadelKeyFileSigner(JSON.stringify({ key, keyId: "7", userId: "svc" }));
    const token = await jwt.sign({ exp: now() + 10 }, signer);
    expect(signer.subject).toBe("svc");
    await expect(jwt.verify(token, () => [signer.publicKey()])).resolves.toBeDefined();
  });

  it.each(["{}", "no json", '{"key":"k","keyId":"1"}'])("refuses %s", (content) => {
    expect(() => new ZitadelKeyFileSigner(content)).toThrow("config_invalid (keyFile)");
  });
});

describe("ZitadelPemDecrypter", () => {
  it("opens a JWE and refuses a foreign one", async () => {
    const pair = await generateKeyPair("RSA-OAEP-256", { extractable: true });
    const jwe = await new CompactEncrypt(new TextEncoder().encode("hello"))
      .setProtectedHeader({ alg: "RSA-OAEP-256", enc: "A256GCM" })
      .encrypt(pair.publicKey);
    const decrypter = new ZitadelPemDecrypter(await exportPKCS8(pair.privateKey));
    await expect(decrypter.decrypt(jwe)).resolves.toBe("hello");
    await expect(decrypter.decrypt("a.b.c.d.e")).rejects.toMatchObject({ code: "token_invalid" });
  });
});

describe("ZitadelKeySet", () => {
  async function setup() {
    const signer = await fakeSigner();
    const time = new ZitadelFixedClock();
    const fetch = vi.fn<typeof globalThis.fetch>(async () =>
      Response.json({ keys: [{ ...signer.publicKey().jwk, kid: "key-1" }] }),
    );
    const set = new ZitadelKeySet("https://a.example/keys", {
      fetch,
      clock: time,
      timeoutMs: 1000,
    });
    return { set, fetch, time };
  }

  it("caches the keys and limits reads for unknown key IDs", async () => {
    const { set, fetch, time } = await setup();
    await set.keys("key-1");
    await set.keys("key-1");
    await set.keys("other");
    expect(fetch).toHaveBeenCalledTimes(1);
    time.advance(11);
    await set.keys("other");
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  it("gives server_unavailable without any key", async () => {
    const { set, fetch } = await setup();
    fetch.mockResolvedValue(new Response(null, { status: 500 }));
    await expect(set.keys()).rejects.toMatchObject({ code: "server_unavailable" });
  });
});

describe("ZitadelThumbprint", () => {
  it("matches the example of RFC 7638", async () => {
    const n =
      "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw";
    const key = { jwk: { kty: "RSA", n, e: "AQAB" }, algorithm: "RS256" };
    await expect(ZitadelThumbprint.of(key)).resolves.toBe(
      "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs",
    );
  });
});

describe("fromPem", () => {
  const bad = "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----";

  it.each([
    ["signer", () => ZitadelPemSigner.fromPem(bad)],
    ["decrypter", () => ZitadelPemDecrypter.fromPem(bad)],
  ])("refuses a %s key that cannot be read", async (field, make) => {
    await expect(make()).rejects.toMatchObject({ code: "config_invalid", details: { field } });
  });

  it("gives a signer and a decrypter with their keys read", async () => {
    const { privateKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
    const pem = privateKey.export({ type: "pkcs8", format: "pem" }) as string;
    const signer = await ZitadelPemSigner.fromPem(pem);
    expect(signer.publicKey().algorithm).toBe("RS256");
    await expect(ZitadelPemDecrypter.fromPem(pem)).resolves.toBeInstanceOf(ZitadelPemDecrypter);
  });
});

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

describe("the shared key vectors", () => {
  type Thumb = { jwk: Record<string, string>; thumbprint: string };

  it.each(vectors<{ cases: Thumb[] }>("thumbprint").cases)(
    "gives the thumbprint $thumbprint",
    async ({ jwk, thumbprint }) => {
      const key = { jwk, algorithm: jwk.alg as string, keyId: undefined };
      await expect(ZitadelThumbprint.of(key)).resolves.toBe(thumbprint);
    },
  );

  const jwe = vectors<{
    privateKeyPem: string;
    ecPrivateKeyPem: string;
    cases: { name: string; key?: string; token: string; plaintext: string | null }[];
  }>("jwe");

  it.each(jwe.cases)("$name", async ({ key, token, plaintext }) => {
    const decrypter =
      key === "ec"
        ? new ZitadelPemDecrypter(jwe.ecPrivateKeyPem, { algorithm: "ECDH-ES+A256KW" })
        : new ZitadelPemDecrypter(jwe.privateKeyPem);
    const opened = await decrypter.decrypt(token).catch(() => null);
    expect(opened).toBe(plaintext);
  });
});

describe("the key cache", () => {
  it("lets a second key set start without a request", async () => {
    const jwk = (await fakeSigner()).publicKey().jwk;
    const services = createServices();
    let requests = 0;
    const counted = {
      ...services,
      fetch: async () => {
        requests += 1;
        return Response.json({ keys: [{ ...jwk, kid: "1" }] });
      },
    };
    await new ZitadelKeySet("https://a.example/keys", counted).keys("1" as never);
    await new ZitadelKeySet("https://a.example/keys", counted).keys("1" as never);
    expect(requests).toBe(1);
  });
});

describe("a cached key set", () => {
  it("is read again from the server for a key that it lacks", async () => {
    const jwk = (await fakeSigner()).publicKey().jwk;
    const services = createServices();
    let kid = "old";
    const rotating = { ...services, fetch: async () => Response.json({ keys: [{ ...jwk, kid }] }) };
    await new ZitadelKeySet("https://b.example/keys", rotating).keys("old" as never);
    kid = "new";
    const keys = await new ZitadelKeySet("https://b.example/keys", rotating).keys("new" as never);
    expect(keys.map((key) => key.keyId)).toEqual(["new"]);
  });
});
