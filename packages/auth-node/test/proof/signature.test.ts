import { readFileSync } from "node:fs";
import { generateKeyPairSync } from "node:crypto";

import { ZitadelAccessToken } from "../../src/credential/credential.ts";
import { ZitadelKeyId } from "../../src/identifier/identifiers.ts";
import { ZitadelPemSigner } from "../../src/jose/jose.ts";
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

// The order of the P-256 group.
const order = 0xffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551n;

function secondForm(header: string): string {
  const bytes = Buffer.from(header.slice("sig1=:".length, -1), "base64");
  const half = order - BigInt(`0x${bytes.subarray(32).toString("hex")}`);
  const other = Buffer.from(half.toString(16).padStart(64, "0"), "hex");
  return `sig1=:${Buffer.concat([bytes.subarray(0, 32), other]).toString("base64")}:`;
}

async function checker(options: { replay?: ZitadelReplayGuard; maxAgeSeconds?: number } = {}) {
  await signer.ready();
  return new ZitadelHttpSignatureChecker([signer.publicKey()], { clock, ...options });
}

describe("ZitadelHttpSignatureSender and ZitadelHttpSignatureChecker", () => {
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

  it("refuses a body over 1 MiB", async () => {
    await expect(prove({ method: "POST", body: "x".repeat((1 << 20) + 1) })).rejects.toMatchObject({
      code: "proof_invalid",
    });
  });

  it("needs a key", () => {
    expect(() => new ZitadelHttpSignatureChecker([])).toThrow("config_invalid (keys)");
  });
});

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

describe("the shared signature vectors", () => {
  const file = vectors<{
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
  }>("http_signature");
  const keys = file.jwks.keys.map((jwk) => ({
    jwk,
    algorithm: jwk.alg as string,
    keyId: jwk.kid as never,
  }));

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
