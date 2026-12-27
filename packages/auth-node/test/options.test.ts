import { generateKeyPairSync } from "node:crypto";
import { ZitadelAuth } from "../src/auth.ts";
import { ZitadelPemSigner } from "../src/jose/jose.ts";
import { ZitadelDPoPSender } from "../src/proof/dpop.ts";
import { fakeSigner } from "../src/testkit/fakes.ts";
import { ZitadelFakeIssuer } from "../src/testkit/issuer.ts";

const receiver = { receive: async () => new Response() };

describe("MissingPartsAreRefused", () => {
  it.each([
    ["a logout receiver without a handler", { "logout-messages": undefined }],
    ["a receiver path that no request can match", { "/logout": receiver }],
  ])("refuses %s", async (_name, logoutReceivers) => {
    const issuer = await ZitadelFakeIssuer.create();
    expect(
      () => new ZitadelAuth(issuer.config(), { logoutReceivers: logoutReceivers as never }),
    ).toThrow("config_invalid (logoutReceivers)");
  });
});

describe("DPoPNeedsAKeyThatItCanUse", () => {
  const rsa = () =>
    generateKeyPairSync("rsa", { modulusLength: 2048 }).privateKey.export({
      type: "pkcs8",
      format: "pem",
    }) as string;

  it("builds with an ES256 key", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { dpop: await fakeSigner() });
    expect(auth.tokens.service().proof).toBeInstanceOf(ZitadelDPoPSender);
  });

  it.each<[string, () => Promise<object>, string]>([
    ["no key", async () => ({ dpop: null }), "dpop"],
    ["a key without a public part", async () => ({ dpop: {} }), "dpop"],
    ["an RS256 key", async () => ({ dpop: await ZitadelPemSigner.fromPem(rsa()) }), "dpop"],
    [
      "two proofs",
      async () => ({
        dpop: await fakeSigner(),
        proofSender: { prove: async (one: Request) => one },
      }),
      "proofSender",
    ],
  ])("refuses %s", async (_name, options, field) => {
    const issuer = await ZitadelFakeIssuer.create();
    const given = await options();
    expect(() => new ZitadelAuth(issuer.config(), given)).toThrow(`config_invalid (${field})`);
  });
});
