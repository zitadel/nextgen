import { generateKeyPairSync, type KeyObject, sign } from "node:crypto";
import { ZitadelAccessToken } from "../../src/credential/credential.ts";
import { ZitadelKeyId } from "../../src/identifier/identifier.ts";
import { publicRequest } from "../../src/proof/dpop.ts";
import { ZitadelPemSigner, ZitadelThumbprint } from "../../src/jose/jose.ts";
import { ZitadelMemoryCache } from "../../src/port/port.ts";
import { ZitadelReplayGuard } from "../../src/proof/replay.ts";
import {
  ZitadelHttpSignatureChecker,
  ZitadelHttpSignatureSender,
} from "../../src/proof/signature.ts";

const { privateKey } = generateKeyPairSync("ec", { namedCurve: "P-256" });

const signer = new ZitadelPemSigner(privateKey.export({ type: "pkcs8", format: "pem" }) as string, {
  algorithm: "ES256",
  keyId: ZitadelKeyId.from("k1"),
});

const clock = { now: () => new Date(1_767_225_600_000) };

const token = ZitadelAccessToken.from("access");

function prove(init: RequestInit = { method: "POST", body: "{}" }) {
  return new ZitadelHttpSignatureSender(signer, { clock }).prove(
    new Request("https://api.example.com/orders?a=1", init),
    token,
    undefined,
  );
}

function secondForm(header: string): string {
  // The order of the P-256 group.
  const order = 0xffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551n;
  const bytes = Buffer.from(header.slice("sig1=:".length, -1), "base64");
  const half = order - BigInt(`0x${bytes.subarray(32).toString("hex")}`);
  const other = Buffer.from(half.toString(16).padStart(64, "0"), "hex");
  return `sig1=:${Buffer.concat([bytes.subarray(0, 32), other]).toString("base64")}:`;
}

async function checker(
  options: { replay?: ZitadelReplayGuard | false; maxAgeSeconds?: number } = {},
) {
  await signer.ready();
  return new ZitadelHttpSignatureChecker([signer.publicKey()], { clock, ...options });
}

const ec1 = generateKeyPairSync("ec", { namedCurve: "P-256" });
const ec2 = generateKeyPairSync("ec", { namedCurve: "P-256" });

const orders = {
  "@method": "GET",
  "@authority": "shop.example.com",
  "@path": "/orders",
  "@query": "?page=2",
};

function signed(key: KeyObject, params: string, components: Record<string, string>): string {
  const lines = [...params.slice(0, params.indexOf(")")).matchAll(/"([^"]+)"/g)]
    .map(([, name]) => `"${name}": ${components[name as string]}\n`)
    .join("");
  const signature = sign("sha256", Buffer.from(`${lines}"@signature-params": ${params}`), {
    key,
    dsaEncoding: "ieee-p1363",
  });
  return `sig1=:${signature.toString("base64")}:`;
}

const getSignature = signed(
  ec1.privateKey,
  '("@method" "@authority" "@path" "@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
  orders,
);
const postSignature = signed(
  ec1.privateKey,
  '("@method" "@authority" "@path" "@query" "content-digest");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
  {
    ...orders,
    "@method": "POST",
    "@query": "?",
    "content-digest": "sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2qX+GI=:",
  },
);
const expiresLaterSignature = signed(
  ec2.privateKey,
  '("@method" "@authority" "@path" "@query");created=1800000000;expires=1800000030;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"',
  orders,
);
const expiredSignature = signed(
  ec2.privateKey,
  '("@method" "@authority" "@path" "@query");created=1800000000;expires=1799999970;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"',
  orders,
);
const unreadableExpirySignature = signed(
  ec2.privateKey,
  '("@method" "@authority" "@path" "@query");created=1800000000;expires=soon;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"',
  orders,
);

const file = {
  cases: [
    {
      name: "get",
      method: "GET",
      url: "https://shop.example.com/orders?page=2",
      headers: {
        Signature: getSignature,
        "Signature-Input":
          'sig1=("@method" "@authority" "@path" "@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
      },
      valid: true,
    },
    {
      name: "post with body",
      method: "POST",
      url: "https://shop.example.com/orders",
      headers: {
        "Content-Digest": "sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2qX+GI=:",
        Signature: postSignature,
        "Signature-Input":
          'sig1=("@method" "@authority" "@path" "@query" "content-digest");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
      },
      body: '{"a":1}',
      valid: true,
    },
    {
      name: "other method",
      method: "DELETE",
      url: "https://shop.example.com/orders?page=2",
      headers: {
        Signature: getSignature,
        "Signature-Input":
          'sig1=("@method" "@authority" "@path" "@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
      },
      valid: false,
    },
    {
      name: "other host",
      method: "GET",
      url: "https://evil.example.com/orders?page=2",
      headers: {
        Signature: getSignature,
        "Signature-Input":
          'sig1=("@method" "@authority" "@path" "@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
      },
      valid: false,
    },
    {
      name: "other query",
      method: "GET",
      url: "https://shop.example.com/orders?page=3",
      headers: {
        Signature: getSignature,
        "Signature-Input":
          'sig1=("@method" "@authority" "@path" "@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
      },
      valid: false,
    },
    {
      name: "changed body",
      method: "POST",
      url: "https://shop.example.com/orders",
      headers: {
        "Content-Digest": "sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2qX+GI=:",
        Signature: postSignature,
        "Signature-Input":
          'sig1=("@method" "@authority" "@path" "@query" "content-digest");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
      },
      body: '{"a":2}',
      valid: false,
    },
    {
      name: "no signature",
      method: "GET",
      url: "https://shop.example.com/orders?page=2",
      headers: {
        "Signature-Input":
          'sig1=("@method" "@authority" "@path" "@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"',
      },
      valid: false,
    },
    {
      name: "expires later",
      method: "GET",
      url: "https://shop.example.com/orders?page=2",
      headers: {
        Signature: expiresLaterSignature,
        "Signature-Input":
          'sig1=("@method" "@authority" "@path" "@query");created=1800000000;expires=1800000030;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"',
      },
      valid: true,
    },
    {
      name: "expired by its own parameter",
      method: "GET",
      url: "https://shop.example.com/orders?page=2",
      headers: {
        Signature: expiredSignature,
        "Signature-Input":
          'sig1=("@method" "@authority" "@path" "@query");created=1800000000;expires=1799999970;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"',
      },
      valid: false,
    },
    {
      name: "expires that is not a number",
      method: "GET",
      url: "https://shop.example.com/orders?page=2",
      headers: {
        Signature: unreadableExpirySignature,
        "Signature-Input":
          'sig1=("@method" "@authority" "@path" "@query");created=1800000000;expires=soon;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"',
      },
      valid: false,
    },
  ],
  jwks: {
    keys: [
      {
        ...(ec1.publicKey.export({ format: "jwk" }) as Record<string, string>),
        use: "sig",
        kid: "ec-1",
        alg: "ES256",
      },
      {
        ...(ec2.publicKey.export({ format: "jwk" }) as Record<string, string>),
        use: "sig",
        kid: "ec-2",
        alg: "ES256",
      },
    ],
  },
  maxAgeSeconds: 60,
  now: 1800000000,
} as {
  now: number;
  maxAgeSeconds: number;
  jwks: { keys: Record<string, string>[] };
  cases: {
    name: string;
    method: string;
    url: string;
    headers: Record<string, string>;
    body?: string;
    valid: boolean;
  }[];
};

const keys = file.jwks.keys.map((jwk) => ({
  jwk,
  algorithm: jwk.alg as string,
  keyId: jwk.kid as never,
}));

describe("ABoundTokenNeedsTheKeyOfTheSignature", () => {
  it("accepts a bound token only from the key that it is bound to", async () => {
    const check = await checker();
    const jkt = await ZitadelThumbprint.of(signer.publicKey());
    expect(check.bindsKey).toBe(true);
    await expect(check.check(await prove(), { cnf: { jkt } })).resolves.toBeInstanceOf(Headers);
    for (const cnf of [{ jkt: "another" }, { "x5t#S256": jkt }, {}]) {
      await expect(check.check(await prove(), { cnf })).rejects.toMatchObject({
        code: "proof_invalid",
      });
    }
  });
});

describe("AReplayAtTheLastMomentIsRefused", () => {
  it("remembers a signature until after the end of its window", async () => {
    let now = 1_767_225_600_000 - 60_000;
    const moving = { now: () => new Date(now) };
    await signer.ready();
    const check = new ZitadelHttpSignatureChecker([signer.publicKey()], { clock: moving });
    const request = await prove();
    await check.check(request, {});
    now += 120_000;
    await expect(check.check(request, {})).rejects.toMatchObject({ code: "proof_repeated" });
  });
});

describe("ASecondFormOfTheSignatureIsStillAReplay", () => {
  // ECDSA accepts (r, s) and (r, n - s) for the same signed data.
  it("refuses a used request that has the second form of its signature", async () => {
    const check = await checker({ replay: new ZitadelReplayGuard(new ZitadelMemoryCache()) });
    const request = await prove();
    const again = new Request(request.clone(), { headers: request.headers });
    again.headers.set("signature", secondForm(request.headers.get("signature") as string));
    expect(again.headers.get("signature")).not.toBe(request.headers.get("signature"));
    await check.check(request, {});
    await expect(check.check(again, {})).rejects.toMatchObject({ code: "proof_repeated" });
  });
});

describe("AnEmptyBodyHasADigest", () => {
  it.each(["POST", "PUT", "PATCH"])("signs the digest of an empty %s", async (method) => {
    const request = await prove({ method });
    expect(request.headers.get("signature-input")).toContain('"content-digest"');
    await expect((await checker()).check(request, {})).resolves.toBeInstanceOf(Headers);
  });

  it("refuses a body that was added to a signed request", async () => {
    const signed = await prove({});
    const added = new Request(signed.url, { method: "POST", headers: signed.headers, body: "x" });
    await expect((await checker()).check(added, {})).rejects.toMatchObject({
      code: "proof_invalid",
    });
  });

  it.each([
    ["removed", undefined],
    ["replaced with an empty one", ""],
  ])("refuses a signed request whose body was %s", async (_name, body) => {
    const signed = await prove({ method: "POST", body: '{"amount":1}' });
    const stripped = new Request(signed.url, {
      method: "POST",
      headers: signed.headers,
      ...(body !== undefined && { body }),
    });
    await expect((await checker()).check(stripped, {})).rejects.toMatchObject({
      code: "proof_invalid",
    });
  });

  it("refuses a multipart body", async () => {
    const form = new FormData();
    form.set("a", "1");
    const request = await prove({ method: "POST", body: form });
    await expect((await checker()).check(request, {})).rejects.toMatchObject({
      code: "proof_invalid",
    });
  });
});

describe("ReplayProtectionIsOnByDefault", () => {
  it("refuses a repeated request without a configured replay guard", async () => {
    const check = await checker();
    const request = await prove();
    await check.check(request, {});
    await expect(check.check(request, {})).rejects.toMatchObject({ code: "proof_repeated" });
  });

  it("accepts a repeated request when the replay check is off", async () => {
    const check = await checker({ replay: false });
    const request = await prove();
    await check.check(request, {});
    await expect(check.check(request, {})).resolves.toBeInstanceOf(Headers);
  });

  it("accepts two equal requests of the same second", async () => {
    const check = await checker();
    await check.check(await prove(), {});
    await expect(check.check(await prove(), {})).resolves.toBeInstanceOf(Headers);
  });
});

describe("Signature", () => {
  it("accepts a signed request and leaves its body readable", async () => {
    const request = await prove();
    await expect((await checker()).check(request, {})).resolves.toBeInstanceOf(Headers);
    await expect(request.text()).resolves.toBe("{}");
  });

  it("accepts a request without a body", async () => {
    await expect((await checker()).check(await prove({}), {})).resolves.toBeInstanceOf(Headers);
  });

  it.each([
    ["another body", (request: Request) => new Request(request, { body: "[]" })],
    ["another method", (request: Request) => new Request(request, { method: "PUT" })],
    [
      "another address",
      (request: Request) =>
        new Request("https://api.example.com/other?a=1", {
          method: "POST",
          headers: request.headers,
          body: "{}",
        }),
    ],
    [
      "another token",
      (request: Request) => {
        const changed = new Request(request);
        changed.headers.set("authorization", "Bearer other");
        return changed;
      },
    ],
    [
      "no signature",
      (request: Request) => {
        const changed = new Request(request);
        changed.headers.delete("signature-input");
        return changed;
      },
    ],
  ])("refuses %s", async (_name, change) => {
    const request = change(await prove());
    await expect((await checker()).check(request, {})).rejects.toMatchObject({
      code: "proof_invalid",
    });
  });

  it("refuses an old signature", async () => {
    const late = new ZitadelHttpSignatureChecker([signer.publicKey()], {
      clock: { now: () => new Date(1_767_225_700_000) },
    });
    await expect(late.check(await prove(), {})).rejects.toMatchObject({ code: "proof_invalid" });
  });

  it("refuses a signature that was used before", async () => {
    const guard = new ZitadelReplayGuard(new ZitadelMemoryCache());
    const check = await checker({ replay: guard });
    const request = await prove();
    await check.check(request, {});
    await expect(check.check(request, {})).rejects.toMatchObject({ code: "proof_repeated" });
  });

  it("refuses a body over 1 MiB", async () => {
    await expect(prove({ method: "POST", body: "x".repeat((1 << 20) + 1) })).rejects.toMatchObject({
      code: "proof_invalid",
    });
  });

  it("refuses a body that was read before the check", async () => {
    const request = await prove();
    await request.text();
    await expect((await checker()).check(request, {})).rejects.toMatchObject({
      code: "proof_invalid",
    });
  });

  it("needs a key", () => {
    expect(() => new ZitadelHttpSignatureChecker([])).toThrow("config_invalid (keys)");
  });

  const signedWith = async (names: string[], headers: Record<string, string> = {}) => {
    const request = await prove();
    for (const [name, value] of Object.entries(headers)) {
      request.headers.set(name, value);
    }
    const input = request.headers.get("signature-input") as string;
    const extra = names.map((name) => ` ${JSON.stringify(name)}`).join("");
    const params = input.slice("sig1=".length).replace(")", `${extra})`);
    const covered = params.slice(1, params.indexOf(")")).split(" ");
    const url = new URL(request.url);
    const values: Record<string, string> = {
      "@method": request.method,
      "@authority": url.host,
      "@path": url.pathname,
      "@query": url.search,
    };
    const lines = covered.map((quoted) => {
      const name = JSON.parse(quoted) as string;
      return `${quoted}: ${values[name] ?? request.headers.get(name)}\n`;
    });
    const data = new TextEncoder().encode(`${lines.join("")}"@signature-params": ${params}`);
    const signature = Buffer.from(await signer.sign(data)).toString("base64");
    request.headers.set("signature-input", `sig1=${params}`);
    request.headers.set("signature", `sig1=:${signature}:`);
    return request;
  };
  const filler = (count: number) => Array.from({ length: count }, (_, index) => `x-${index}`);
  const filled = Object.fromEntries(filler(40).map((name) => [name, "1"]));

  it("accepts 32 covered names", async () => {
    const request = await signedWith(filler(26), filled);
    await expect((await checker()).check(request, {})).resolves.toBeInstanceOf(Headers);
  });

  it.each<[string, string[], Record<string, string>]>([
    ["a name twice", ["@method"], {}],
    ["a name twice in another case", ["Content-Digest"], {}],
    ["33 names", filler(27), filled],
    ["more than 64 KiB", ["x-big"], { "x-big": "a".repeat(65_536) }],
  ])("refuses a signature over %s", async (_name, names, headers) => {
    const request = await signedWith(names, headers);
    await expect((await checker()).check(request, {})).rejects.toMatchObject({
      code: "proof_invalid",
    });
  });

  it("does not sign more than 64 KiB", async () => {
    const sender = new ZitadelHttpSignatureSender(signer, { clock });
    const long = new Request(`https://api.example.com/${"a".repeat(65_536)}`);
    await expect(sender.prove(long, token, undefined)).rejects.toMatchObject({
      code: "credential_failed",
    });
  });

  it("signs a configured address without its default port", async () => {
    const request = await prove();
    const moved = new Request("http://internal:8080/orders?a=1", request);
    const seen = publicRequest(moved, "https://api.example.com:443", true);
    await expect((await checker()).check(seen, {})).resolves.toBeInstanceOf(Headers);
  });
});

describe("SignatureVectors", () => {
  it.each(file.cases)("$name", async (one) => {
    const checker = new ZitadelHttpSignatureChecker(keys, {
      clock: { now: () => new Date(file.now * 1000) },
      maxAgeSeconds: file.maxAgeSeconds,
    });
    const request = new Request(one.url, {
      method: one.method,
      headers: one.headers,
      ...(one.body && { body: one.body }),
    });
    const passed = await checker.check(request, {}).then(
      () => true,
      () => false,
    );
    expect(passed).toBe(one.valid);
  });
});

describe("TheCreatedTimeIsDigitsOnly", () => {
  const sent = async (change: (created: string) => string) => {
    const altering = {
      publicKey: () => signer.publicKey(),
      sign: async (data: Uint8Array) => {
        const text = new TextDecoder().decode(data);
        const altered = text.replace(/created=(\d+)/, (_, found) => `created=${change(found)}`);
        return signer.sign(new TextEncoder().encode(altered));
      },
    };
    const request = await new ZitadelHttpSignatureSender(altering as never, { clock }).prove(
      new Request("https://api.example.com/orders"),
      token,
      undefined,
    );
    const input = request.headers.get("signature-input") as string;
    const headers = new Headers(request.headers);
    headers.set(
      "signature-input",
      input.replace(/created=(\d+)/, (_, found) => `created=${change(found)}`),
    );
    return new Request(request.url, { headers });
  };

  it("accepts digits", async () => {
    const check = await checker();
    await expect(check.check(await sent((found) => found), {})).resolves.toBeDefined();
  });

  it.each([
    ["a fraction", (found: string) => `${found}.0`],
    ["an exponent", (found: string) => `${found}e0`],
    ["a sign", (found: string) => `+${found}`],
    ["a hex number", (found: string) => `0x${Number(found).toString(16)}`],
    ["a quoted number", (found: string) => `"${found}"`],
  ])("refuses %s", async (_name, change) => {
    const check = await checker();
    await expect(check.check(await sent(change), {})).rejects.toMatchObject({
      code: "proof_invalid",
    });
  });
});
