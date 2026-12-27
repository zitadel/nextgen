import { ZitadelAccessToken } from "../src/credential/credential.ts";
import { faked } from "./fixture.ts";
import { ZitadelReplayGuard } from "../src/proof/replay.ts";
import { generateKeyPairSync } from "node:crypto";

import { ZitadelKeyId, ZitadelResourceUrl } from "../src/identifier/identifier.ts";
import { ZitadelPemSigner } from "../src/jose/jose.ts";
import { ZitadelHttpSignatureChecker, ZitadelHttpSignatureSender } from "../src/proof/signature.ts";
import { api, application } from "./fixture.ts";

// The signature covers the public address of the API. The request arrives at the
// address of the server, as behind a proxy.
async function arriving(origin: string, signed: Request): Promise<Request> {
  return new Request(`${origin}/api`, {
    method: signed.method,
    headers: signed.headers,
    ...(signed.body !== null && { body: await signed.arrayBuffer() }),
  });
}

describe("a signed request", () => {
  it("needs the signature when the API checks it", async () => {
    const { privateKey } = generateKeyPairSync("ec", { namedCurve: "P-256" });
    const signer = new ZitadelPemSigner(
      privateKey.export({ type: "pkcs8", format: "pem" }) as string,
      { algorithm: "ES256", keyId: ZitadelKeyId.from("k1") },
    );
    await signer.ready();
    await using app = await application("zitadel");
    const resource = app.auth.resource(ZitadelResourceUrl.from(api), {
      callers: ["user", "service"],
      proofs: [new ZitadelHttpSignatureChecker([signer.publicKey()])],
    });
    app.protect("/api", resource.guard());
    const token = await app.auth.tokens.service({ resource: ZitadelResourceUrl.from(api) }).token();
    const unsigned = await fetch(`${app.url}/api`, {
      headers: { authorization: `Bearer ${token.reveal()}` },
    });
    expect(unsigned.status).toBe(401);
    const plain = new Request(`${api}/api`, {
      headers: { authorization: `Bearer ${token.reveal()}` },
    });
    const signed = await new ZitadelHttpSignatureSender(signer).prove(plain, token, undefined);
    expect((await fetch(await arriving(app.url, signed))).status).toBe(200);
  });
});

describe("a signed request that is refused", () => {
  async function signed() {
    const { privateKey } = generateKeyPairSync("ec", { namedCurve: "P-256" });
    const signer = new ZitadelPemSigner(
      privateKey.export({ type: "pkcs8", format: "pem" }) as string,
      { algorithm: "ES256", keyId: ZitadelKeyId.from("k1") },
    );
    await signer.ready();
    const app = await faked();
    const resource = app.auth.resource(ZitadelResourceUrl.from(api), {
      proofs: [
        new ZitadelHttpSignatureChecker([signer.publicKey()], {
          replay: new ZitadelReplayGuard(app.auth.services.cache),
        }),
      ],
    });
    app.protect("/api", resource.guard());
    const token = ZitadelAccessToken.from(await app.issuer.token({ aud: api }));
    const request = await new ZitadelHttpSignatureSender(signer).prove(
      new Request(`${api}/api`, { method: "POST", body: "{}" }),
      token,
      undefined,
    );
    return { app, request: await arriving(app.url, request) };
  }

  it("refuses a request whose body was changed", async () => {
    const { app, request } = await signed();
    await using _ = app;
    const response = await fetch(new Request(request, { body: "[]" }));
    expect(response.status).toBe(401);
  });

  it("refuses a request that was sent before", async () => {
    const { app, request } = await signed();
    await using _ = app;
    expect((await fetch(request.clone())).status).toBe(200);
    expect((await fetch(request)).status).toBe(401);
  });
});
