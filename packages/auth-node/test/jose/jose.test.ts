import {
  constants,
  createCipheriv,
  createHash,
  createHmac,
  diffieHellman,
  generateKeyPairSync,
  type KeyObject,
  publicEncrypt,
  randomBytes,
  sign,
} from "node:crypto";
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

const bad = ["-----BEGIN", "AAAA", "-----END"]
  .map((line, index) => (index === 1 ? line : `${line} PRIVATE KEY-----`))
  .join("\n");

type Thumb = { jwk: Record<string, string>; thumbprint: string };

const rsaPair = generateKeyPairSync("rsa", { modulusLength: 2048 });
const ecPair = generateKeyPairSync("ec", { namedCurve: "P-256" });

function pkcs8(key: KeyObject): string {
  return key.export({ type: "pkcs8", format: "pem" }) as string;
}

function publicMembers(key: KeyObject): Record<string, string> {
  return key.export({ format: "jwk" }) as Record<string, string>;
}

function flipFirstByte(bytes: Buffer): Buffer {
  return Buffer.from([(bytes[0] ?? 0) ^ 1, ...bytes.subarray(1)]);
}

function unusedBitsSet(token: string): string {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";
  return `${token.slice(0, -1)}${alphabet[alphabet.indexOf(token.slice(-1)) + 1]}`;
}

function lengthPrefixed(bytes: Buffer): Buffer {
  return Buffer.concat([uint32(bytes.length), bytes]);
}

function uint32(value: number): Buffer {
  const bytes = Buffer.alloc(4);
  bytes.writeUInt32BE(value);
  return bytes;
}

interface Jwe {
  alg?: string;
  enc?: string;
  header?: Record<string, unknown>;
  list?: boolean;
  apu?: string;
  apv?: string;
  epk?: (members: Record<string, string>, ephemeral: KeyObject) => unknown;
  wrappedKey?: (bytes: Buffer) => Buffer;
  keyLength?: number;
  ivLength?: number;
  tagLength?: number;
}

function jweToken(how: Jwe = {}): string {
  const { alg = "RSA-OAEP-256", enc = "A256GCM", apu = "", apv = "" } = how;
  const keyLength = how.keyLength ?? (enc === "A128GCM" ? 16 : 32);
  const ephemeral = generateKeyPairSync("ec", { namedCurve: "P-256" });
  const rsa = alg.startsWith("RSA");
  const members = publicMembers(ephemeral.publicKey);
  const header = {
    alg,
    enc,
    ...(!rsa && { epk: how.epk ? how.epk(members, ephemeral.privateKey) : members }),
    ...how.header,
  };
  const head = base64Url(JSON.stringify(how.list ? [] : header));
  let key: Buffer = randomBytes(keyLength);
  let wrapped: Buffer = Buffer.alloc(0);
  if (rsa) {
    wrapped = publicEncrypt(
      {
        key: rsaPair.publicKey,
        oaepHash: "sha256",
        padding: alg === "RSA1_5" ? constants.RSA_PKCS1_PADDING : constants.RSA_PKCS1_OAEP_PADDING,
      },
      key,
    );
  } else {
    const wraps = alg.endsWith("KW");
    const bits = wraps ? 256 : keyLength * 8;
    const derived = createHash("sha256")
      .update(
        Buffer.concat([
          uint32(1),
          diffieHellman({ privateKey: ephemeral.privateKey, publicKey: ecPair.publicKey }),
          lengthPrefixed(Buffer.from(wraps ? alg : enc)),
          lengthPrefixed(Buffer.from(apu)),
          lengthPrefixed(Buffer.from(apv)),
          uint32(bits),
        ]),
      )
      .digest()
      .subarray(0, bits / 8);
    if (wraps) {
      const wrapping = createCipheriv("id-aes256-wrap", derived, Buffer.alloc(8, 0xa6));
      wrapped = Buffer.concat([wrapping.update(key), wrapping.final()]);
    } else {
      key = derived;
    }
  }
  wrapped = how.wrappedKey?.(wrapped) ?? wrapped;
  const iv = randomBytes(how.ivLength ?? (enc.includes("CBC") ? 16 : 12));
  let sealed: Buffer;
  let tag: Buffer;
  if (enc.includes("CBC")) {
    const cipher = createCipheriv("aes-128-cbc", key.subarray(16), iv);
    sealed = Buffer.concat([cipher.update("hello"), cipher.final()]);
    const length = Buffer.alloc(8);
    length.writeBigUInt64BE(BigInt(head.length * 8));
    tag = createHmac("sha256", key.subarray(0, 16))
      .update(Buffer.concat([Buffer.from(head), iv, sealed, length]))
      .digest()
      .subarray(0, 16);
  } else {
    const cipher = createCipheriv(key.length === 16 ? "aes-128-gcm" : "aes-256-gcm", key, iv, {
      authTagLength: how.tagLength ?? 16,
    });
    cipher.setAAD(Buffer.from(head));
    sealed = Buffer.concat([cipher.update("hello"), cipher.final()]);
    tag = cipher.getAuthTag();
  }
  return [head, ...[wrapped, iv, sealed, tag].map((part) => base64Url(part))].join(".");
}

const jwe = {
  cases: [
    {
      name: "RSA-OAEP-256 with A256GCM",
      token: jweToken(),
      plaintext: "hello",
    },
    {
      name: "RSA-OAEP-256 with A128CBC-HS256",
      token: jweToken({ enc: "A128CBC-HS256" }),
      plaintext: null,
    },
    {
      name: "changed",
      token: `${jweToken().slice(0, -4)}AAAA`,
      plaintext: null,
    },
    {
      name: "RSA1_5",
      token: jweToken({ alg: "RSA1_5" }),
      plaintext: null,
    },
    {
      name: "not encrypted",
      token: "a.b.c",
      plaintext: null,
    },
    {
      name: "ECDH-ES+A256KW with A256GCM",
      key: "ec",
      token: jweToken({ alg: "ECDH-ES+A256KW" }),
      plaintext: "hello",
    },
    {
      name: "ECDH-ES without key wrap",
      key: "ec",
      token: jweToken({ alg: "ECDH-ES" }),
      plaintext: null,
    },
    {
      name: "ECDH-ES+A256KW with A128GCM",
      key: "ec",
      token: jweToken({ alg: "ECDH-ES+A256KW", enc: "A128GCM" }),
      plaintext: null,
    },
    {
      name: "apu and apv",
      token: jweToken({
        alg: "ECDH-ES+A256KW",
        header: { apu: base64Url("sender"), apv: base64Url("receiver") },
        apu: "sender",
        apv: "receiver",
      }),
      key: "ec",
      plaintext: "hello",
    },
    {
      name: "white space around the token",
      token: `\n ${jweToken()} \r\n`,
      plaintext: "hello",
    },
    {
      name: "crit that is null",
      token: jweToken({ header: { crit: null } }),
      plaintext: null,
    },
    {
      name: "crit that names a header",
      token: jweToken({ header: { crit: ["x"], x: 1 } }),
      plaintext: null,
    },
    {
      name: "zip",
      token: jweToken({ header: { zip: "DEF" } }),
      plaintext: null,
    },
    {
      name: "zip that is null",
      token: jweToken({ header: { zip: null } }),
      plaintext: null,
    },
    {
      name: "tag of 12 bytes",
      token: jweToken({ tagLength: 12 }),
      plaintext: null,
    },
    {
      name: "initial value of 16 bytes",
      token: jweToken({ ivLength: 16 }),
      plaintext: null,
    },
    {
      name: "content key of 16 bytes",
      token: jweToken({ keyLength: 16 }),
      plaintext: null,
    },
    {
      name: "alg in lower case",
      token: jweToken({ header: { alg: "rsa-oaep-256" } }),
      plaintext: null,
    },
    {
      name: "enc in upper case",
      token: jweToken({ header: { enc: undefined, ENC: "A256GCM" } }),
      plaintext: null,
    },
    {
      name: "four parts",
      token: jweToken().split(".").slice(0, 4).join("."),
      plaintext: null,
    },
    {
      name: "six parts",
      token: `${jweToken()}.AAAA`,
      plaintext: null,
    },
    {
      name: "header that is a list",
      token: jweToken({ list: true }),
      plaintext: null,
    },
    {
      name: "padding",
      token: `${jweToken()}==`,
      plaintext: null,
    },
    {
      name: "line break in a part",
      token: jweToken().replace(/(\.[^.]{4})([^.]*\.[^.]*)$/, "$1\n$2"),
      plaintext: null,
    },
    {
      name: "unused bits set",
      token: unusedBitsSet(jweToken()),
      plaintext: null,
    },
    {
      name: "RSA algorithm for an EC key",
      token: jweToken(),
      key: "ec",
      plaintext: null,
    },
    {
      name: "EC algorithm for an RSA key",
      token: jweToken({ alg: "ECDH-ES+A256KW" }),
      plaintext: null,
    },
    {
      name: "epk that is missing",
      token: jweToken({ alg: "ECDH-ES+A256KW", epk: () => undefined }),
      key: "ec",
      plaintext: null,
    },
    {
      name: "epk of another key type",
      token: jweToken({ alg: "ECDH-ES+A256KW", epk: (members) => ({ ...members, kty: "RSA" }) }),
      key: "ec",
      plaintext: null,
    },
    {
      name: "epk that names another curve",
      token: jweToken({ alg: "ECDH-ES+A256KW", epk: (members) => ({ ...members, crv: "P-384" }) }),
      key: "ec",
      plaintext: null,
    },
    {
      name: "epk on P-384",
      token: jweToken({
        alg: "ECDH-ES+A256KW",
        epk: () => publicMembers(generateKeyPairSync("ec", { namedCurve: "P-384" }).publicKey),
      }),
      key: "ec",
      plaintext: null,
    },
    {
      name: "epk with a private member",
      token: jweToken({
        alg: "ECDH-ES+A256KW",
        epk: (members, ephemeral) => ({
          ...members,
          ...ephemeral.export({ format: "jwk" }),
        }),
      }),
      key: "ec",
      plaintext: null,
    },
    {
      name: "epk with a coordinate that is a list",
      token: jweToken({
        alg: "ECDH-ES+A256KW",
        epk: (members) => ({ ...members, x: [members.x] }),
      }),
      key: "ec",
      plaintext: null,
    },
    {
      name: "epk that is not on the curve",
      token: jweToken({
        alg: "ECDH-ES+A256KW",
        epk: (members) => ({ ...members, y: base64Url(new Uint8Array(32).fill(1)) }),
      }),
      key: "ec",
      plaintext: null,
    },
    {
      name: "wrapped key changed",
      token: jweToken({ alg: "ECDH-ES+A256KW", wrappedKey: flipFirstByte }),
      key: "ec",
      plaintext: null,
    },
    {
      name: "apu that is a number",
      token: jweToken({ alg: "ECDH-ES+A256KW", header: { apu: 1 } }),
      key: "ec",
      plaintext: null,
    },
    {
      name: "apu that is not base64url",
      token: jweToken({ alg: "ECDH-ES+A256KW", header: { apu: "!" } }),
      key: "ec",
      plaintext: null,
    },
  ],
  privateKeyPem: pkcs8(rsaPair.privateKey),
  ecPrivateKeyPem: pkcs8(ecPair.privateKey),
  weakPrivateKeyPem: pkcs8(generateKeyPairSync("rsa", { modulusLength: 1024 }).privateKey),
} as {
  privateKeyPem: string;
  ecPrivateKeyPem: string;
  weakPrivateKeyPem: string;
  cases: { name: string; key?: string; token: string; plaintext: string | null }[];
};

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
  it.each(jwe.cases)("$name", async ({ key, token, plaintext }) => {
    const decrypter =
      key === "ec"
        ? new ZitadelPemDecrypter(jwe.ecPrivateKeyPem, { algorithm: "ECDH-ES+A256KW" })
        : new ZitadelPemDecrypter(jwe.privateKeyPem);
    const opened = await decrypter.decrypt(token).catch(() => null);
    expect(opened).toBe(plaintext);
  });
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

  it.each(["{}", "no json", "null", '{"key":"k","keyId":"1"}'])("refuses %s", (content) => {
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

describe("ASEC1ECKeyIsRefused", () => {
  it.each([
    ["signer", (pem: string) => ZitadelPemSigner.fromPem(pem, { algorithm: "ES256" })],
    [
      "decrypter",
      (pem: string) => ZitadelPemDecrypter.fromPem(pem, { algorithm: "ECDH-ES+A256KW" }),
    ],
  ])("refuses a SEC1 EC key for a %s", async (field, make) => {
    const { privateKey } = generateKeyPairSync("ec", { namedCurve: "P-256" });
    const pem = privateKey.export({ type: "sec1", format: "pem" }) as string;
    await expect(make(pem)).rejects.toMatchObject({ code: "config_invalid", details: { field } });
  });
});

describe("CustomAlgorithmsNamedNoneOrHSAreRefused", () => {
  it.each(["none", "HS256"])("refuses %s", async (name) => {
    const custom = new ZitadelJwt({ algorithms: [{ name, verify: async () => true }] });
    const token = `${base64Url(JSON.stringify({ alg: name }))}.${base64Url("{}")}.`;
    const keys = () => [{ jwk: {}, algorithm: name }];
    await expect(custom.verify(token, keys, { requireExpiry: false })).rejects.toMatchObject({
      code: "token_invalid",
    });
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

const thumbprints = (
  {
    cases: [
      {
        jwk: {
          kty: "RSA",
          n: "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw",
          e: "AQAB",
          alg: "RS256",
          kid: "2011-04-29",
        },
        thumbprint: "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs",
      },
    ],
  } as { cases: Thumb[] }
).cases;

describe("ThumbprintVectors", () => {
  it.each(thumbprints)("gives the thumbprint $thumbprint", async ({ jwk, thumbprint }) => {
    const key = { jwk, algorithm: jwk.alg as string, keyId: undefined };
    await expect(ZitadelThumbprint.of(key)).resolves.toBe(thumbprint);
  });
});

describe("RefusedKeys", () => {
  type Refused = { name: string; jwk: Record<string, string>; token: string };
  const claims = JSON.stringify({
    aud: ["https://api.example.com"],
    client_id: "app",
    exp: 1800003600,
    iat: 1800000000,
    iss: "https://zitadel.example.com",
    jti: "j1",
    sub: "ada",
  });
  const signingInput = (alg: string) =>
    `${base64Url(JSON.stringify({ alg, kid: "refused", typ: "at+jwt" }))}.${base64Url(claims)}`;
  const es256 = () => {
    const input = signingInput("ES256");
    const signature = sign("sha256", Buffer.from(input), {
      key: ecPair.privateKey,
      dsaEncoding: "ieee-p1363",
    });
    return `${input}.${base64Url(signature)}`;
  };
  const forged = () => {
    const input = signingInput("RS256");
    const digest = Buffer.concat([
      Buffer.from("3031300d060960864801650304020105000420", "hex"),
      createHash("sha256").update(input).digest(),
    ]);
    const signature = Buffer.concat([
      Buffer.from([0, 1]),
      Buffer.alloc(256 - 3 - digest.length, 0xff),
      Buffer.from([0]),
      digest,
    ]);
    return `${input}.${base64Url(signature)}`;
  };
  const ecPublic = publicMembers(ecPair.publicKey) as { x: string; y: string };
  const x = Buffer.from(ecPublic.x, "base64url");
  const y = Buffer.from(ecPublic.y, "base64url");
  const rsaModulus = publicMembers(rsaPair.publicKey).n as string;
  const file = {
    refusedKeys: [
      {
        name: "private member",
        jwk: publicMembers(ecPair.privateKey),
        token: es256(),
      },
      {
        name: "coordinates of the wrong length",
        jwk: {
          ...ecPublic,
          x: base64Url(x.subarray(0, 31)),
          y: base64Url(Buffer.concat([x.subarray(31), y])),
        },
        token: es256(),
      },
      {
        name: "padded coordinate",
        jwk: { ...ecPublic, x: `${ecPublic.x}=` },
        token: es256(),
      },
      {
        name: "RSA exponent of one",
        jwk: { kty: "RSA", n: rsaModulus, e: "AQ" },
        token: forged(),
      },
      {
        name: "RSA exponent that is even",
        jwk: { kty: "RSA", n: rsaModulus, e: "BA" },
        token: forged(),
      },
    ],
    now: 1800000000,
  } as { now: number; refusedKeys: Refused[] };
  it.each(file.refusedKeys)("refuses a key with $name", async ({ jwk, token }) => {
    const at = new ZitadelJwt({ clock: { now: () => new Date(file.now * 1000) } });
    const algorithm = jwk.kty === "RSA" ? "RS256" : "ES256";
    await expect(
      at.verify(token, () => [{ jwk, algorithm, keyId: undefined }]),
    ).rejects.toMatchObject({ code: "token_invalid" });
  });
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
