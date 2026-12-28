import { createPrivateKey, generateKeyPairSync } from "node:crypto";
import { ZitadelAccessToken, ZitadelSealer } from "../../src/credential/credential.ts";
import { ZitadelSecret } from "../../src/credential/token.ts";
import { ZitadelAuthError, ZitadelChallenge } from "../../src/failure/failure.ts";
import { ZitadelPemSigner } from "../../src/jose/jose.ts";
import { ZitadelMemoryCache } from "../../src/port/port.ts";
import {
  bindingChallenges,
  publicRequest,
  readToken,
  ZitadelDPoPChecker,
  ZitadelDPoPSender,
} from "../../src/proof/dpop.ts";
import { ZitadelReplayGuard } from "../../src/proof/replay.ts";
import { proofCheckerContract, proofSenderContract } from "../../src/testkit/contracts.ts";
import { vectorFile, ran } from "../__fixtures__/vectors.ts";

interface Vector {
  readonly name: string;
  readonly now: number;
  readonly method: string;
  readonly url: string;
  readonly token: string;
  readonly jkt: string;
  readonly proof: string;
  readonly result: string;
}

const file = vectorFile("dpop") as {
  readonly privateKey: Record<string, string>;
  readonly thumbprint: string;
  readonly token: string;
  readonly ath: string;
  readonly cases: readonly Vector[];
  readonly targets: readonly { readonly address: string; readonly htu: string }[];
};

const vectorPem = createPrivateKey({ key: file.privateKey, format: "jwk" }).export({
  type: "pkcs8",
  format: "pem",
}) as string;

const vectorSigner = new ZitadelPemSigner(vectorPem, { algorithm: "EdDSA" });

const at = (seconds: number) => ({ now: () => new Date(seconds * 1000) });
const system = { now: () => new Date() };

function checker(
  clock: { now(): Date } = system,
  options: Omit<ConstructorParameters<typeof ZitadelDPoPChecker>[1], "clock"> = {},
) {
  return new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache({ clock })), {
    clock,
    ...options,
  });
}

const boundTo = (jkt: string) => (jkt === "" ? {} : { cnf: { jkt } });
const claims = boundTo(file.thumbprint);

function incoming(method: string, url: string, token: string, proof: string): Request {
  return new Request(url, { method, headers: { authorization: `DPoP ${token}`, dpop: proof } });
}

// A fresh request with a valid proof of the key of the vectors.
function proven(clock: { now(): Date } = system, nonce?: string): Promise<Request> {
  return new ZitadelDPoPSender(vectorSigner, { clock }).prove(
    new Request("https://api.example.com/orders"),
    ZitadelAccessToken.from("at"),
    nonce,
  );
}

async function refusal(check: Promise<unknown>): Promise<ZitadelAuthError & { headers?: Headers }> {
  const error = await check.then(
    () => undefined,
    (thrown: unknown) => thrown,
  );
  expect(ZitadelAuthError.is(error)).toBe(true);
  return error as ZitadelAuthError & { headers?: Headers };
}

const part = (jwt: string, index: number) =>
  JSON.parse(Buffer.from(jwt.split(".")[index] as string, "base64url").toString()) as Record<
    string,
    unknown
  >;

describe("DPoPVectors", () => {
  it.each(file.cases)(
    "gives $result for $name",
    ran(file.cases, async (one) => {
      const check = checker(at(one.now)).check(
        incoming(one.method, one.url, one.token, one.proof),
        boundTo(one.jkt),
      );
      const got = await check.then(
        () => "ok",
        (error: ZitadelAuthError) => error.serverError,
      );
      expect(got).toBe(one.result);
    }),
  );
});

describe("DPoPSender", () => {
  const clock = at(1_700_000_000);

  it("names its key and algorithm", async () => {
    const sender = new ZitadelDPoPSender(vectorSigner, { clock });
    await expect(sender.thumbprint()).resolves.toBe(file.thumbprint);
    await expect(sender.algorithm()).resolves.toBe("EdDSA");
  });

  it("signs the method, the address, the token and the nonce", async () => {
    const sender = new ZitadelDPoPSender(vectorSigner, { clock });
    const request = new Request("https://API.example.com:443/orders?page=1#x", { method: "POST" });
    const token = ZitadelAccessToken.from(file.token);
    const out = await sender.prove(request, token, "n-1");
    expect(request.headers.get("dpop")).toBeNull();
    expect(out.headers.get("authorization")).toBe(`DPoP ${file.token}`);
    const proof = out.headers.get("dpop") as string;
    expect(part(proof, 0)).toMatchObject({ typ: "dpop+jwt", jwk: { kty: "OKP" } });
    expect(part(proof, 0).jwk).not.toHaveProperty("d");
    expect(part(proof, 1)).toMatchObject({
      htm: "POST",
      htu: "https://api.example.com/orders",
      iat: 1_700_000_000,
      ath: file.ath,
      nonce: "n-1",
    });
    // A token request has no token, and each proof has its own ID.
    const again = await sender.prove(request, undefined, undefined);
    const next = part(again.headers.get("dpop") as string, 1);
    expect(again.headers.get("authorization")).toBeNull();
    expect(next).not.toHaveProperty("ath");
    expect(next).not.toHaveProperty("nonce");
    expect(next.jti).not.toBe(part(proof, 1).jti);
  });

  it.each(proofSenderContract(() => new ZitadelDPoPSender(vectorSigner)))("$name", ({ run }) =>
    run(),
  );
});

describe("DPoPTargets", () => {
  it.each(file.targets)(
    "writes $address as $htu",
    ran(file.targets, async ({ address, htu }) => {
      const out = await new ZitadelDPoPSender(vectorSigner).prove(
        new Request(address),
        undefined,
        undefined,
      );
      expect(part(out.headers.get("dpop") as string, 1).htu).toBe(htu);
    }),
  );

  it.each([
    ["https://a.example/%24%26%2B%3A%3D%40", "https://a.example/$&+:=@"],
    ["https://a.example/!*'();,", "https://a.example/%21%2A%27%28%29%3B%2C"],
    ["https://a.example/%ff%c3%A9", "https://a.example/%FF%C3%A9"],
  ])("escapes the path of %s as the other libraries do", async (address, htu) => {
    const out = await new ZitadelDPoPSender(vectorSigner).prove(
      new Request(address),
      undefined,
      undefined,
    );
    expect(part(out.headers.get("dpop") as string, 1).htu).toBe(htu);
  });
});

describe("DPoPCheckerContract", () => {
  it.each(
    proofCheckerContract(
      () => checker(),
      claims,
      () => proven(),
    ),
  )("$name", ({ run }) => run());
});

describe("AProofWorksOnce", () => {
  it("keeps a proof used for as long as it is fresh, and no longer refused ones", async () => {
    let seconds = 1_700_000_000;
    const clock = { now: () => new Date(seconds * 1000) };
    // The client is ahead by the whole window, so the proof stays fresh for two.
    const request = await proven(at(1_700_000_300));
    const one = checker(clock);
    await refusal(one.check(new Request(request, { method: "PUT" }), claims));
    await expect(one.check(request, claims)).resolves.toBeInstanceOf(Headers);
    for (const later of [0, 600]) {
      seconds = 1_700_000_000 + later;
      const error = await refusal(one.check(request, claims));
      expect(error.code).toBe("proof_repeated");
      expect(error.serverError).toBe("invalid_dpop_proof");
    }
  });

  it("fails closed with a cache that fails", async () => {
    const cache = new ZitadelMemoryCache();
    cache.addIfAbsent = () => Promise.reject(new Error("down"));
    const down = new ZitadelDPoPChecker(new ZitadelReplayGuard(cache));
    const error = await refusal(down.check(await proven(), claims));
    expect(error.code).toBe("store_unavailable");
  });
});

describe("DPoPNonce", () => {
  it("asks for its own nonce and renews it after half a window", async () => {
    let seconds = 1_700_000_000;
    const clock = { now: () => new Date(seconds * 1000) };
    const sealer = new ZitadelSealer([ZitadelSecret.from("0123456789abcdef0123456789abcdef")]);
    const one = checker(clock, { nonce: sealer });
    const ask = async (nonce?: string) => one.check(await proven(clock, nonce), claims);
    const first = await refusal(ask());
    expect(first.serverError).toBe("use_dpop_nonce");
    const fresh = first.headers?.get("dpop-nonce") as string;
    await expect(sealer.open("dpop-nonce", fresh)).resolves.toBe("1700000000");
    expect((await ask(fresh)).get("dpop-nonce")).toBeNull();
    expect((await refusal(ask("forged"))).serverError).toBe("use_dpop_nonce");
    seconds += 180;
    expect((await ask(fresh)).get("dpop-nonce")).not.toBeNull();
    seconds += 180;
    const expired = await refusal(ask(fresh));
    expect(expired.serverError).toBe("use_dpop_nonce");
    expect(expired.headers?.get("dpop-nonce")).not.toBeNull();
  });
});

describe("AProofNeedsOneTokenOfTheDPoPScheme", () => {
  it.each([
    ["two proofs", (h: Headers) => h.append("dpop", h.get("dpop") as string)],
    ["bearer", (h: Headers) => h.set("authorization", "Bearer at")],
    ["no token", (h: Headers) => h.delete("authorization")],
    ["two tokens", (h: Headers) => h.append("authorization", "DPoP at")],
  ])("refuses %s", async (_name, change) => {
    const request = await proven();
    change(request.headers);
    await refusal(checker().check(request, claims));
  });

  it("refuses a cnf claim that is no object", async () => {
    await refusal(checker().check(await proven(), { cnf: "x" }));
  });

  it.each([
    ["Bearer a", { scheme: "Bearer", token: "a" }],
    ["dpop a", { scheme: "DPoP", token: "a" }],
    ["DPoP  a", { scheme: "DPoP", token: "a" }],
    ["Basic a", { scheme: "" }],
    ["DPoP", { scheme: "DPoP", invalid: true }],
    ["DPoP a, b", { scheme: "DPoP", invalid: true }],
    ["Basic a, Bearer b", { scheme: "Bearer", invalid: true }],
  ])("reads the token of %s", (authorization, want) => {
    const request = new Request("https://a.example/", { headers: { authorization } });
    expect(readToken(request)).toEqual(want);
  });

  it("gives a checker the public address and leaves the body of the request", async () => {
    const request = new Request("http://10.0.0.1:8080/a%2Fb?c=1", { method: "POST", body: "x" });
    const seen = publicRequest(request, "https://api.example.com/base", true);
    expect(seen.url).toBe("https://api.example.com/a%2Fb?c=1");
    await expect(seen.text()).resolves.toBe("x");
    await expect(request.text()).resolves.toBe("x");
    const used = publicRequest(request, "https://api.example.com", true);
    expect(used.bodyUsed).toBe(true);
  });

  it("offers Bearer only without a DPoP checker", () => {
    const [only, ...rest] = bindingChallenges({ error: "invalid_token" }, "DPoP", []);
    expect(rest).toEqual([]);
    expect(String(only)).toBe(String(new ZitadelChallenge({ error: "invalid_token" })));
  });
});

describe("DPoPConfiguration", () => {
  const replay = new ZitadelReplayGuard(new ZitadelMemoryCache());

  it.each([
    ["a wide window", { windowSeconds: 360 }],
    ["no window", { windowSeconds: 0 }],
    ["none", { algorithms: ["none"] }],
    ["a shared secret", { algorithms: ["HS256"] }],
    ["no algorithm", { algorithms: [] }],
    ["no sealer", { nonce: {} as ZitadelSealer }],
  ])("refuses %s", (_name, options) => {
    expect(() => new ZitadelDPoPChecker(replay, options)).toThrow("config_invalid");
  });

  it("needs a replay guard", () => {
    expect(() => new ZitadelDPoPChecker(undefined as never)).toThrow("replayGuard");
  });

  it("accepts only its algorithms", async () => {
    const one = checker(system, { algorithms: ["ES256"], allowBearer: true });
    expect([one.allowBearer, one.algorithms, one.bindsKey]).toEqual([true, ["ES256"], true]);
    await refusal(one.check(await proven(), claims));
  });

  it.each(["RS256", "ES384"])("refuses a sender key for %s", async (algorithm) => {
    const { privateKey } =
      algorithm === "RS256"
        ? generateKeyPairSync("rsa", { modulusLength: 2048 })
        : generateKeyPairSync("ec", { namedCurve: "P-384" });
    const pem = privateKey.export({ type: "pkcs8", format: "pem" }) as string;
    const read = await ZitadelPemSigner.fromPem(pem, { algorithm });
    expect(() => new ZitadelDPoPSender(read)).toThrow("dpop");
    // A key that is read on the first use is refused then.
    const later = new ZitadelDPoPSender(new ZitadelPemSigner(pem, { algorithm }));
    await expect(later.thumbprint()).rejects.toThrow("dpop");
  });

  it("refuses no signer", () => {
    expect(() => new ZitadelDPoPSender(undefined as never)).toThrow("dpop");
  });
});
