import { faked } from "./fixture.ts";
import { application, server } from "./fixture.ts";

describe("discovery", () => {
  it("finds the endpoints of the server", async () => {
    await using app = await application("zitadel");
    const metadata = await app.auth.metadata();
    expect(metadata.tokenEndpoint).toBe(`${server}/zitadel/token`);
  });

  it("fails early for an address without a server", async () => {
    await using app = await application("http://127.0.0.1:1", { timeoutMs: 2000 });
    await expect(app.auth.ready()).rejects.toMatchObject({ temporary: true });
  });
});

describe("discovery of a server that fails", () => {
  const path = "/.well-known/openid-configuration";
  const reads = (app: Awaited<ReturnType<typeof faked>>) =>
    app.issuer.requests.filter((one) => one.url.pathname === path).length;

  it("reads the document once", async () => {
    await using app = await faked();
    await app.auth.metadata();
    await app.auth.metadata();
    expect(reads(app)).toBe(1);
  });

  it("reads the document again after an outage", async () => {
    await using app = await faked();
    app.issuer.answers.set(path, () => new Response(null, { status: 503 }));
    await expect(app.auth.metadata()).rejects.toMatchObject({ code: "server_unavailable" });
    app.issuer.answers.delete(path);
    await expect(app.auth.metadata()).resolves.toHaveProperty("tokenEndpoint");
  });
});
