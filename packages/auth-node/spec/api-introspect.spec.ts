import { faked } from "./fixture.ts";
import { ZitadelResourceUrl } from "../src/identifier/identifiers.ts";
import { ZitadelRemoteVerifier } from "../src/resource/resource.ts";
import { api, application } from "./fixture.ts";

describe("token checks at the server", () => {
  it("refuses a token the server does not know", async () => {
    await using app = await application("zitadel");
    app.protect(
      "/api",
      app.auth
        .resource(ZitadelResourceUrl.from(api), {
          verifier: new ZitadelRemoteVerifier(app.auth.tokenClient),
          callers: ["user", "service"],
        })
        .guard(),
    );
    const response = await fetch(`${app.url}/api`, {
      headers: { authorization: "Bearer unknown" },
    });
    expect(response.status).toBe(401);
  });
});

describe("a check at the server", () => {
  async function guarded(app: Awaited<ReturnType<typeof faked>>, audience = api) {
    const verifier = new ZitadelRemoteVerifier(app.auth.tokenClient);
    app.protect("/api", app.auth.resource(ZitadelResourceUrl.from(audience), { verifier }).guard());
    const token = await app.issuer.token({ aud: api });
    return () => fetch(`${app.url}/api`, { headers: { authorization: `Bearer ${token}` } });
  }

  it("accepts a token that the server calls active", async () => {
    await using app = await faked();
    expect((await (await guarded(app))()).status).toBe(200);
  });

  it("refuses an active token for another API", async () => {
    await using app = await faked();
    const call = await guarded(app, "https://other.example.com");
    expect((await call()).status).toBe(401);
  });

  it("answers 503 when the server cannot be asked", async () => {
    await using app = await faked();
    app.issuer.answers.set("/introspect", () => new Response(null, { status: 503 }));
    expect((await (await guarded(app))()).status).toBe(503);
  });
});
