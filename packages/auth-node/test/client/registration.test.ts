import { ZitadelClientDocument } from "../../src/client/registration.ts";
import { fakeSigner } from "../../src/testkit/index.ts";

const url = new URL("https://agent.example.com/client.json");
const info = { name: "a", redirectUrls: [new URL("https://a.example/cb")] };

describe("ClientDocument", () => {
  it("serves itself with a lifetime", async () => {
    const handle = new ZitadelClientDocument({ url, info, cacheForSeconds: 600 }).handler();
    const response = await handle(new Request(url));
    expect(response.headers.get("cache-control")).toBe("public, max-age=600");
    await expect(response.json()).resolves.toMatchObject({
      client_id: url.href,
      application_type: "web",
      token_endpoint_auth_method: "none",
    });
    expect((await handle(new Request(url, { method: "POST" }))).status).toBe(405);
    expect((await handle(new Request(new URL("/other", url)))).status).toBe(404);
  });

  it("says native for local redirect addresses only", async () => {
    const local = { name: "a", redirectUrls: [new URL("http://127.0.0.1/cb")] };
    const document = new ZitadelClientDocument({ url, info: local });
    expect(document.toJSON()).toMatchObject({ application_type: "native" });
  });

  it("lists the public key of a signer", async () => {
    const signer = await fakeSigner();
    const document = new ZitadelClientDocument({ url, info, signer });
    expect(document.toJSON()).toMatchObject({
      token_endpoint_auth_method: "private_key_jwt",
      jwks: { keys: [{ use: "sig", alg: signer.publicKey().algorithm }] },
    });
  });

  it("applies where the server reads documents", async () => {
    const document = new ZitadelClientDocument({ url, info });
    await expect(document.client({})).resolves.toBeUndefined();
    await expect(
      document.client({ clientIdMetadataDocumentSupported: true }),
    ).resolves.toMatchObject({ clientId: url.href });
  });

  it.each([
    "https://agent.example.com",
    "http://agent.example.com/c.json",
    "https://u@agent.example.com/c.json",
    "https://agent.example.com/c.json#x",
  ])("refuses %s", async (address) => {
    expect(() => new ZitadelClientDocument({ url: new URL(address), info })).toThrow(
      "config_invalid (clientDocument)",
    );
  });
});
