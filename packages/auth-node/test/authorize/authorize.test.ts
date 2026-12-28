import {
  meetsAssurance,
  randomValue,
  ZitadelAssuranceStep,
  type ZitadelAuthorizeAnswer,
  ZitadelIssuerStep,
  ZitadelPkceStep,
  ZitadelResourceStep,
  ZitadelStateStep,
} from "../../src/authorize/authorize.ts";
import { ZitadelSealer, ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelAttemptCookie } from "../../src/login/redirect.ts";
import { createServices } from "../../src/port/port.ts";

const answer: ZitadelAuthorizeAnswer = {
  params: new URLSearchParams({ state: "s" }),
  state: "s",
  nonce: "n",
  verifier: "v",
  issuer: "https://a.example",
  issuerRequired: false,
};
const request = { params: new URLSearchParams() };

async function challengeOf(verifier: string): Promise<string> {
  const hash = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(verifier));
  return Buffer.from(hash).toString("base64url");
}

const fixedRandom = (bytes: Uint8Array) => ({
  getRandomValues: <T extends ArrayBufferView | null>(out: T) => {
    (out as unknown as Uint8Array).set(bytes);
    return out;
  },
});

describe("PKCEVectorOfRFC7636", () => {
  it("keeps the internal parts out of the public module", async () => {
    const found = Object.keys(await import("../../src/authorize/index.ts"));
    for (const name of ["randomValue"]) {
      expect(found).not.toContain(name);
    }
  });
  it("gives the challenge of the RFC", async () => {
    const verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk";
    const step = new ZitadelPkceStep(fixedRandom(Buffer.from(verifier, "base64url")));
    const out = await step.prepare(request);
    expect(out.verifier).toBe(verifier);
    expect(out.params.get("code_challenge")).toBe("E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM");
  });
});

describe("StateStep", () => {
  it("adds a new state and nonce without changing the request", async () => {
    const out = await new ZitadelStateStep().prepare(request);
    expect(out.params.get("state")).toBe(out.state);
    expect(out.state).not.toBe(out.nonce);
    expect(request.params.size).toBe(0);
  });

  it("accepts the state of the attempt", async () => {
    await expect(new ZitadelStateStep().accept(answer)).resolves.toBeDefined();
  });

  it.each(["", "state=x", "state=s&state=s"])("refuses the answer %s", async (query) => {
    const step = new ZitadelStateStep();
    await expect(
      step.accept({ ...answer, params: new URLSearchParams(query) }),
    ).rejects.toMatchObject({ code: "callback_invalid" });
  });

  it("fails without random bytes", () => {
    const random = {
      getRandomValues: () => {
        throw new Error("no random");
      },
    };
    expect(() => randomValue(random)).toThrow("no random");
  });
});

describe("PKCEStep", () => {
  it("sends the S256 challenge and never the verifier", async () => {
    const out = await new ZitadelPkceStep().prepare(request);
    expect(out.params.get("code_challenge_method")).toBe("S256");
    expect(out.params.get("code_challenge")).toBe(await challengeOf(out.verifier as string));
    expect(out.params.toString()).not.toContain(out.verifier);
  });

  it("refuses an answer without a verifier", async () => {
    await expect(new ZitadelPkceStep().accept({ ...answer, verifier: "" })).rejects.toMatchObject({
      code: "callback_invalid",
    });
  });
});

describe("IssuerStep", () => {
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

describe("ResourceAndAssuranceSteps", () => {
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

describe("AssuranceMet", () => {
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

describe("AssuranceHasOneJSONForm", () => {
  const assurance = { mfa: true, maxAgeSeconds: 300, acr: ["a"] };

  async function written() {
    const sealer = new ZitadelSealer([ZitadelSecret.from("a".repeat(32))]);
    const cookies = new ZitadelAttemptCookie(sealer, createServices());
    const header = await cookies.write([
      {
        state: "s",
        nonce: "n",
        verifier: "v",
        return_to: "/",
        created_at: Math.floor(Date.now() / 1000),
        assurance,
      },
    ]);
    return { sealer, cookies, header };
  }

  it("writes the shared names", async () => {
    const { sealer, header } = await written();
    const value = header.slice(header.indexOf("=") + 1, header.indexOf(";"));
    expect(await sealer.open("attempt", value)).toContain(
      '"assurance":{"mfa":true,"maxAgeSeconds":300,"acrValues":["a"]}',
    );
  });

  it("reads what it wrote", async () => {
    const { cookies, header } = await written();
    const request = new Request("https://app.example.com/", {
      headers: { cookie: header.split(";")[0] as string },
    });
    const [back] = await cookies.read(request);
    expect(back?.assurance).toEqual(assurance);
  });
});

const pkce = (
  {
    cases: [
      {
        verifier: "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk",
        challenge: "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
      },
      {
        verifier: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
        challenge: "ZtNPunH49FD35FWYhT5Tv8I7vRKQJ8uxMaL0_9eHjNA",
      },
      {
        verifier: "0123456789-._~ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefgh",
        challenge: "i_caBufRJjOkDKFmp-Kjis2bTbI-Qv4ZqkKLiIwoPp8",
      },
    ],
  } as { cases: { verifier: string; challenge: string }[] }
).cases;

describe("PKCEVectors", () => {
  it.each(pkce)("gives the challenge of $verifier", async ({ verifier, challenge }) => {
    // The verifier is made of the random bytes, so the bytes give it back.
    const bytes = Buffer.from(verifier, "base64url");
    if (bytes.toString("base64url") !== verifier) {
      expect(await challengeOf(verifier)).toBe(challenge);
      return;
    }
    const out = await new ZitadelPkceStep(fixedRandom(bytes)).prepare(request);
    expect(out.params.get("code_challenge")).toBe(challenge);
  });
});
