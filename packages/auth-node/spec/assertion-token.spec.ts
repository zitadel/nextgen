import { faked } from "./fixture.ts";
import { ZitadelKeyFileSigner } from "../src/node/key-file-signer.ts";
import { generateKeyPairSync } from "node:crypto";

import { ZitadelKeyId, ZitadelScope } from "../src/identifier/identifiers.ts";
import { ZitadelPemSigner } from "../src/jose/jose.ts";
import { application } from "./fixture.ts";

describe("a service account", () => {
  it("gets a token with a signed assertion", async () => {
    const { privateKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
    const signer = new ZitadelPemSigner(
      privateKey.export({ type: "pkcs8", format: "pem" }) as string,
      { algorithm: "RS256", keyId: ZitadelKeyId.from("k1") },
    );
    await using app = await application("zitadel");
    await app.auth.ready();
    const token = await app.auth.tokens
      .assertion("robot", signer, { scopes: [ZitadelScope.from("openid")] })
      .token();
    expect(token.reveal()).not.toBe("");
  });
});

describe("a service account that cannot get a token", () => {
  it("passes on the refusal of the server", async () => {
    const { privateKey } = generateKeyPairSync("rsa", { modulusLength: 2048 });
    const signer = new ZitadelPemSigner(
      privateKey.export({ type: "pkcs8", format: "pem" }) as string,
      { algorithm: "RS256", keyId: ZitadelKeyId.from("k1") },
    );
    await using app = await faked();
    app.issuer.answers.set("/token", () =>
      Response.json({ error: "invalid_grant" }, { status: 400 }),
    );
    await expect(app.auth.tokens.assertion("robot", signer).token()).rejects.toMatchObject({
      code: "server_refused",
      serverError: "invalid_grant",
    });
  });

  it("refuses a file that is not a key", async () => {
    await expect(ZitadelKeyFileSigner.open("package.json")).rejects.toMatchObject({
      code: "config_invalid",
    });
  });
});
