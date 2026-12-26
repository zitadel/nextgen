import { ZitadelFixedRegistration, ZitadelMemoryTokenStore } from "../../../src/mcp/client.ts";
import { registrationContract, tokenStoreContract } from "../../../src/mcp/testkit/testkit.ts";
import { parseServerMetadata } from "../../../src/metadata/metadata.ts";

const issuer = "https://issuer.example.com";
const server = parseServerMetadata({ issuer, token_endpoint: `${issuer}/token` }, issuer);

describe("tokenStoreContract", () => {
  it.each(tokenStoreContract(() => new ZitadelMemoryTokenStore()))("$name", async ({ run }) => {
    await expect(run()).resolves.toBeUndefined();
  });

  it("finds a store that gives a value twice", async () => {
    const store = new ZitadelMemoryTokenStore();
    const twice = {
      get: (key: string) => store.get(key),
      put: (key: string, value: string, life: number) => store.put(key, value, life),
      take: (key: string) => store.get(key),
    };
    const [, once] = tokenStoreContract(() => twice);
    await expect(once?.run()).rejects.toThrow("successful takes");
  });
});

describe("registrationContract", () => {
  const create = () =>
    new ZitadelFixedRegistration({ issuer: server.issuer as never, clientId: "c" as never });

  it.each(registrationContract(create, server))("$name", async ({ run }) => {
    await expect(run()).resolves.toBeUndefined();
  });
});
