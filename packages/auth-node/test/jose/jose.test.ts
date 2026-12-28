import { generateKeyPairSync } from "node:crypto";
import {
  base64Url,
  fromBase64Url,
  ZitadelJwt,
  ZitadelKeyFileSigner,
  ZitadelPemDecrypter,
  ZitadelPemSigner,
  ZitadelStandardAlgorithms,
  ZitadelThumbprint,
} from "../../src/jose/jose.ts";
import { ZitadelFixedClock, fakeSigner } from "../../src/testkit/fakes.ts";
import { vectorFile as vectors, ran } from "../__fixtures__/vectors.ts";

const clock = new ZitadelFixedClock();

const now = () => Math.floor(clock.now().getTime() / 1000);

const jwt = new ZitadelJwt({ clock });

async function signed(claims: Record<string, unknown>, header: Record<string, unknown> = {}) {
  const signer = await fakeSigner();
  const token = await jwt.sign(claims, signer, header);
  return { token, keys: () => [signer.publicKey()] };
}

function newPem(algorithm: string): string {
  const { privateKey } =
    algorithm === "EdDSA"
      ? generateKeyPairSync("ed25519")
      : algorithm.startsWith("ES")
        ? generateKeyPairSync("ec", { namedCurve: algorithm === "ES384" ? "P-384" : "P-256" })
        : generateKeyPairSync("rsa", { modulusLength: 2048 });
  return privateKey.export({ type: "pkcs8", format: "pem" }) as string;
}

const bad = "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----";

type Thumb = { jwk: Record<string, string>; thumbprint: string };

const jwe = vectors<{
  privateKeyPem: string;
  ecPrivateKeyPem: string;
  weakPrivateKeyPem: string;
  cases: { name: string; key?: string; token: string; plaintext: string | null }[];
}>("jwe");

describe("CheckTime", () => {
  it("keeps the internal parts out of the public module", async () => {
    const found = Object.keys(await import("../../src/jose/index.ts"));
    for (const name of ["base64Url", "fromBase64Url"]) {
      expect(found).not.toContain(name);
    }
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

  it("refuses a token of the future", async () => {
    const { token, keys } = await signed({ exp: now() + 2000, iat: now() + 500 });
    await expect(jwt.verify(token, keys)).rejects.toMatchObject({ code: "token_invalid" });
    const slightly = await signed({ exp: now() - 10, iat: now() + 10 });
    await expect(jwt.verify(slightly.token, slightly.keys)).resolves.toBeDefined();
  });
});

describe("Claims", () => {
  it("accepts a valid token", async () => {
    const { token, keys } = await signed(
      { iss: "i", aud: "a", exp: now() + 10 },
      { typ: "at+jwt" },
    );
    await expect(
      jwt.verify(token, keys, { issuer: "i", audiences: ["a"], types: ["application/at+jwt"] }),
    ).resolves.toMatchObject({ iss: "i" });
  });

  it("reads an audience that is text or a list", async () => {
    for (const aud of ["a", ["b", "a"]]) {
      const { token, keys } = await signed({ aud, sub: "x", exp: now() + 10 });
      await expect(jwt.verify(token, keys, { audiences: ["a"] })).resolves.toMatchObject({
        sub: "x",
        aud,
      });
    }
  });
});

describe("JWEVectors", () => {
  it.each(jwe.cases)(
    "$name",
    ran(jwe.cases, async ({ key, token, plaintext }) => {
      const decrypter =
        key === "ec"
          ? new ZitadelPemDecrypter(jwe.ecPrivateKeyPem, { algorithm: "ECDH-ES+A256KW" })
          : new ZitadelPemDecrypter(jwe.privateKeyPem);
      const opened = await decrypter.decrypt(token).catch(() => null);
      expect(opened).toBe(plaintext);
    }),
  );
});

describe("KeyFileSigner", () => {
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

describe("PEMDecrypter", () => {
  it("opens a JWE and refuses a foreign one", async () => {
    const decrypter = new ZitadelPemDecrypter(jwe.privateKeyPem);
    await expect(decrypter.decrypt(jwe.cases[0]?.token ?? "")).resolves.toBe("hello");
    await expect(decrypter.decrypt("a.b.c.d.e")).rejects.toMatchObject({ code: "token_invalid" });
  });

  it("refuses an RSA key of fewer than 2048 bits", async () => {
    await expect(ZitadelPemDecrypter.fromPem(jwe.weakPrivateKeyPem)).rejects.toMatchObject({
      code: "config_invalid",
    });
    await expect(ZitadelPemSigner.fromPem(jwe.weakPrivateKeyPem)).rejects.toMatchObject({
      code: "config_invalid",
    });
  });

  it("gives a signer and a decrypter with their keys read", async () => {
    const { privateKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
    const pem = privateKey.export({ type: "pkcs8", format: "pem" }) as string;
    const signer = await ZitadelPemSigner.fromPem(pem);
    expect(signer.publicKey().algorithm).toBe("RS256");
    await expect(ZitadelPemDecrypter.fromPem(pem)).resolves.toBeInstanceOf(ZitadelPemDecrypter);
  });
});

describe("ParseRefusesBadTokens", () => {
  it("round trips and refuses other text", () => {
    const bytes = new Uint8Array([251, 255, 254]);
    expect(base64Url(bytes)).toBe("-__-");
    expect(fromBase64Url("-__-")).toEqual(bytes);
    expect(() => fromBase64Url("a+b=")).toThrow("not base64url");
  });

  it("tells a JWT from an opaque token", () => {
    expect(ZitadelJwt.looksLike("a.b.c")).toBe(true);
    expect(ZitadelJwt.looksLike("abc")).toBe(false);
    expect(() => ZitadelJwt.peek("abc")).toThrow("token_invalid");
  });

  it("refuses bad tokens", async () => {
    const { keys } = await signed({ exp: now() + 10 });
    for (const token of ["", "a.b", "a.b.c", "e30.bnVsbA.x"]) {
      await expect(jwt.verify(token, keys), token).rejects.toMatchObject({ code: "token_invalid" });
    }
  });
});

describe("SignAndVerifyEveryAlgorithm", () => {
  it("signs with a PEM key and shows only the public key", async () => {
    const signer = new ZitadelPemSigner(newPem("ES256"), { algorithm: "ES256" });
    expect(() => signer.publicKey()).toThrow("config_invalid");
    const token = await jwt.sign({ exp: now() + 10 }, signer);
    expect(signer.publicKey().jwk).not.toHaveProperty("d");
    await expect(jwt.verify(token, () => [signer.publicKey()])).resolves.toBeDefined();
  });

  it("signs and verifies every algorithm", async () => {
    const other = await fakeSigner();
    for (const { name } of ZitadelStandardAlgorithms) {
      const signer = await ZitadelPemSigner.fromPem(newPem(name), {
        algorithm: name,
      });
      const token = await jwt.sign({ sub: "ada", exp: now() + 10 }, signer);
      await expect(
        jwt.verify(token, () => [signer.publicKey()]),
        name,
      ).resolves.toMatchObject({
        sub: "ada",
      });
      await expect(
        jwt.verify(token, () => [other.publicKey()]),
        name,
      ).rejects.toMatchObject({
        code: "token_invalid",
      });
    }
  });
});

describe("SignerRefusesWrongAlgorithm", () => {
  it("refuses what is not a private key", () => {
    expect(() => new ZitadelPemSigner("hello")).toThrow("config_invalid (signer)");
  });

  it.each([
    ["signer", () => ZitadelPemSigner.fromPem(bad)],
    ["decrypter", () => ZitadelPemDecrypter.fromPem(bad)],
  ])("refuses a %s key that cannot be read", async (field, make) => {
    await expect(make()).rejects.toMatchObject({ code: "config_invalid", details: { field } });
  });

  it("refuses a key of another algorithm", async () => {
    await expect(
      ZitadelPemSigner.fromPem(newPem("ES256"), { algorithm: "RS256" }),
    ).rejects.toMatchObject({ code: "config_invalid" });
  });
});

describe("ThumbprintRFC7638Vector", () => {
  it("matches the example of RFC 7638", async () => {
    const n =
      "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw";
    const key = { jwk: { kty: "RSA", n, e: "AQAB" }, algorithm: "RS256" };
    await expect(ZitadelThumbprint.of(key)).resolves.toBe(
      "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs",
    );
  });
});

const thumbprints = vectors<{ cases: Thumb[] }>("thumbprint").cases;

describe("ThumbprintVectors", () => {
  it.each(thumbprints)(
    "gives the thumbprint $thumbprint",
    ran(thumbprints, async ({ jwk, thumbprint }) => {
      const key = { jwk, algorithm: jwk.alg as string, keyId: undefined };
      await expect(ZitadelThumbprint.of(key)).resolves.toBe(thumbprint);
    }),
  );
});

describe("RefusedKeys", () => {
  type Refused = { name: string; jwk: Record<string, string>; token: string };
  const file = vectors<{ now: number; refusedKeys: Refused[] }>("jwt");
  it.each(file.refusedKeys)(
    "refuses a key with $name",
    ran(file.refusedKeys, async ({ jwk, token }) => {
      const at = new ZitadelJwt({ clock: { now: () => new Date(file.now * 1000) } });
      const algorithm = jwk.kty === "RSA" ? "RS256" : "ES256";
      await expect(
        at.verify(token, () => [{ jwk, algorithm, keyId: undefined }]),
      ).rejects.toMatchObject({ code: "token_invalid" });
    }),
  );
});

describe("VerifyRefusesNoneAndCritical", () => {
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
