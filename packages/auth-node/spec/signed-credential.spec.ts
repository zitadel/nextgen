import { faked } from "./fixture.ts";
import { generateKeyPairSync } from "node:crypto";

import { ZitadelSignedCredential } from "../src/credential/credential.ts";
import { ZitadelKeyId } from "../src/identifier/identifiers.ts";
import { ZitadelPemSigner } from "../src/jose/jose.ts";
import { application } from "./fixture.ts";

describe("a signed credential", () => {
  it("gets a token without a client secret", async () => {
    const { privateKey } = generateKeyPairSync("ec", { namedCurve: "P-256" });
    const signer = new ZitadelPemSigner(
      privateKey.export({ type: "pkcs8", format: "pem" }) as string,
      { algorithm: "ES256", keyId: ZitadelKeyId.from("k1") },
    );
    await signer.ready();
    await using app = await application(
      "zitadel",
      { credential: new ZitadelSignedCredential(signer) },
      { clientSecret: undefined },
    );
    const token = await app.auth.tokens.service().token();
    expect(token.reveal()).not.toBe("");
  });
});

describe("a signed credential that is refused", () => {
  it("passes on the refusal of the server", async () => {
    const { privateKey } = generateKeyPairSync("ec", { namedCurve: "P-256" });
    const signer = new ZitadelPemSigner(
      privateKey.export({ type: "pkcs8", format: "pem" }) as string,
      { algorithm: "ES256", keyId: ZitadelKeyId.from("k1") },
    );
    await signer.ready();
    await using app = await faked(
      { credential: new ZitadelSignedCredential(signer) },
      { clientSecret: undefined },
    );
    app.issuer.answers.set("/token", () =>
      Response.json({ error: "invalid_client" }, { status: 401 }),
    );
    await expect(app.auth.tokens.service().token()).rejects.toMatchObject({
      serverError: "invalid_client",
    });
  });
});
