import { ZitadelClientId } from "../../src/identifier/identifier.ts";
import {
  ZitadelPublicCredential,
  ZitadelSecret,
  ZitadelSecretCredential,
  ZitadelSignedCredential,
} from "../../src/credential/credential.ts";
import { ZitadelJwt } from "../../src/jose/jose.ts";
import { fakeSigner } from "../../src/testkit/fakes.ts";

const clientId = "my client" as never;

const request = {
  url: "https://a.example/token",
  headers: {},
  body: new URLSearchParams({ a: "1" }),
};

describe("PublicCredential", () => {
  it("adds only the client ID without a secret", async () => {
    const out = await new ZitadelPublicCredential(clientId).authenticate(request);
    expect(out.body.toString()).toBe("a=1&client_id=my+client");
    expect(request.body.toString()).toBe("a=1");
  });
});

describe("SecretCredential", () => {
  it("form encodes the Basic header", async () => {
    const out = await new ZitadelSecretCredential(clientId, ZitadelSecret.from("p:w")).authenticate(
      request,
    );
    expect(atob((out.headers.authorization as string).slice(6))).toBe("my+client:p%3Aw");
  });

  it("puts the secret into the body on request", async () => {
    const credential = new ZitadelSecretCredential(clientId, ZitadelSecret.from("pw"), "body");
    expect((await credential.authenticate(request)).body.get("client_secret")).toBe("pw");
  });

  it("sends no secret in the body by default", async () => {
    const out = await new ZitadelSecretCredential(clientId, ZitadelSecret.from("pw")).authenticate(
      request,
    );
    expect(out.body.has("client_secret")).toBe(false);
  });
});

describe("SignedCredential", () => {
  it("signs an assertion for the server", async () => {
    const signer = await fakeSigner();
    const out = await new ZitadelSignedCredential(signer, { clientId }).authenticate(request);
    const claims = ZitadelJwt.peek(out.body.get("client_assertion") as string);
    expect(claims).toMatchObject({ iss: clientId, sub: clientId, aud: "https://a.example" });
  });

  it("uses the client ID and the issuer of the request", async () => {
    const credential = new ZitadelSignedCredential(await fakeSigner());
    const out = await credential.authenticate({
      url: "https://issuer.example.com/oauth/token",
      headers: {},
      body: new URLSearchParams(),
      issuer: "https://issuer.example.com/tenant",
      clientId: ZitadelClientId.from("app"),
    });
    const [header, claims] = (out.body.get("client_assertion") as string)
      .split(".")
      .slice(0, 2)
      .map((part) => JSON.parse(atob(part.replace(/-/g, "+").replace(/_/g, "/"))));
    expect([header.typ, claims.sub, claims.aud]).toEqual([
      "client-authentication+jwt",
      "app",
      "https://issuer.example.com/tenant",
    ]);
  });

  it("is refused without any client ID", async () => {
    const credential = new ZitadelSignedCredential(await fakeSigner());
    await expect(
      credential.authenticate({
        url: "https://a.example",
        headers: {},
        body: new URLSearchParams(),
      }),
    ).rejects.toMatchObject({ code: "config_invalid" });
  });

  it("the assertion verifies", async () => {
    const signer = await fakeSigner();
    const out = await new ZitadelSignedCredential(signer, { clientId }).authenticate(request);
    const claims = await new ZitadelJwt().verify(out.body.get("client_assertion") as string, () => [
      signer.publicKey(),
    ]);
    expect(claims.jti).toBeTruthy();
  });
});
