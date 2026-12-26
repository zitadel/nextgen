import { readFileSync } from "node:fs";
import {
  meetsAssurance,
  ZitadelAssuranceStep,
  type ZitadelAuthorizeAnswer,
  ZitadelIssuerStep,
  ZitadelPkceStep,
  ZitadelResourceStep,
  ZitadelStateStep,
} from "../../src/authorize/authorize.ts";

const answer: ZitadelAuthorizeAnswer = {
  params: new URLSearchParams({ state: "s" }),
  state: "s",
  nonce: "n",
  verifier: "v",
  issuer: "https://a.example",
  issuerRequired: false,
};
const request = { params: new URLSearchParams() };

describe("ZitadelStateStep", () => {
  it("adds a new state and nonce without changing the request", async () => {
    const out = await new ZitadelStateStep().prepare(request);
    expect(out.params.get("state")).toBe(out.state);
    expect(out.state).not.toBe(out.nonce);
    expect(request.params.size).toBe(0);
  });

  it.each(["", "state=x", "state=s&state=s"])("refuses the answer %s", async (query) => {
    const step = new ZitadelStateStep();
    await expect(
      step.accept({ ...answer, params: new URLSearchParams(query) }),
    ).rejects.toMatchObject({
      code: "callback_invalid",
    });
  });
});

describe("ZitadelPkceStep", () => {
  it("sends the S256 challenge and never the verifier", async () => {
    const out = await new ZitadelPkceStep().prepare(request);
    expect(out.params.get("code_challenge_method")).toBe("S256");
    expect(out.params.get("code_challenge")).toHaveLength(43);
    expect(out.params.toString()).not.toContain(out.verifier);
  });
});

describe("ZitadelIssuerStep", () => {
  const step = new ZitadelIssuerStep();

  it("accepts the right issuer, or none if not announced", async () => {
    const params = new URLSearchParams({ iss: "https://a.example" });
    await expect(step.accept({ ...answer, params })).resolves.toBeDefined();
    await expect(step.accept(answer)).resolves.toBeDefined();
  });

  it("refuses another or a missing announced issuer", async () => {
    const params = new URLSearchParams({ iss: "https://a.example/" });
    await expect(step.accept({ ...answer, params })).rejects.toMatchObject({
      code: "issuer_mismatch",
    });
    await expect(step.accept({ ...answer, issuerRequired: true })).rejects.toMatchObject({
      code: "issuer_mismatch",
    });
  });
});

describe("ZitadelResourceStep and ZitadelAssuranceStep", () => {
  it("add their parameters", async () => {
    const resource = await new ZitadelResourceStep([
      "https://a/1" as never,
      "https://a/2" as never,
    ]).prepare(request);
    expect(resource.params.getAll("resource")).toHaveLength(2);
    const out = await new ZitadelAssuranceStep({ mfa: true, maxAgeSeconds: 60 }).prepare(request);
    expect(out.params.toString()).toBe("max_age=60&acr_values=mfa");
  });

  it("refuses a maximum age of 0", () => {
    expect(() => new ZitadelAssuranceStep({ maxAgeSeconds: 0 })).toThrow("maxAgeSeconds");
  });
});

describe("meetsAssurance", () => {
  const rules = { now: new Date(100_000), leewaySeconds: 0, mfaAcrValues: ["mfa"] };

  it.each([
    [{ mfa: true }, { amr: ["mfa"] }, true],
    [{ mfa: true }, { acr: "mfa" }, true],
    [{ mfa: true }, { amr: ["pwd"] }, false],
    [{ acr: ["gold"] }, { acr: "gold" }, true],
    [{ acr: ["gold"] }, {}, false],
    [{ maxAgeSeconds: 60 }, { authTime: new Date(50_000) }, true],
    [{ maxAgeSeconds: 10 }, { authTime: new Date(50_000) }, false],
    [{ maxAgeSeconds: 10 }, {}, false],
  ])("%j with %j gives %s", (assurance, login, expected) => {
    expect(meetsAssurance(assurance, login, rules)).toBe(expected);
  });
});

const vectors = <T>(name: string): T =>
  JSON.parse(
    readFileSync(new URL(`../../../auth-testdata/vectors/${name}.json`, import.meta.url), "utf8"),
  ) as T;

describe("the shared PKCE vectors", () => {
  it.each(vectors<{ cases: { verifier: string; challenge: string }[] }>("pkce").cases)(
    "gives the challenge of $verifier",
    async ({ verifier, challenge }) => {
      // The verifier is made of the random bytes, so the bytes give it back.
      const bytes = Buffer.from(verifier, "base64url");
      if (bytes.toString("base64url") !== verifier) {
        const hash = await crypto.subtle.digest("SHA-256", Buffer.from(verifier));
        expect(Buffer.from(hash).toString("base64url")).toBe(challenge);
        return;
      }
      const step = new ZitadelPkceStep({
        getRandomValues: <T extends ArrayBufferView | null>(out: T) => {
          (out as unknown as Uint8Array).set(bytes);
          return out;
        },
      });
      const request = await step.prepare({ params: new URLSearchParams() });
      expect(request.params.get("code_challenge")).toBe(challenge);
    },
  );
});
