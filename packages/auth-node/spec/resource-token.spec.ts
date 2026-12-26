import { ZitadelV5Dialect } from "../src/dialect/dialect.ts";
import { ZitadelResourceUrl } from "../src/identifier/identifiers.ts";
import { api, application, logIn, logInWith, stored } from "./fixture.ts";

const resource = ZitadelResourceUrl.from(api);

async function sessionOf(app: Awaited<ReturnType<typeof application>>, cookie: string) {
  const session = await app.auth.sessions.load(new Request(app.url, { headers: { cookie } }));
  if (session === undefined) {
    throw new Error("no session");
  }
  return session;
}

describe("a token for one more API", () => {
  it("is added to the session", async () => {
    await using app = await application("zitadel", { sessionSource: stored() });
    const session = await sessionOf(app, await logInWith(app, { resources: [resource] }));
    const next = await app.auth.tokens.accessTokenFor(session, resource);
    expect(next.accessTokenFor(resource).reveal()).toBeTruthy();
  });

  it("is refused for an API that the login did not ask for", async () => {
    await using app = await application("zitadel", { sessionSource: stored() });
    const session = await sessionOf(app, await logIn(app));
    await expect(app.auth.tokens.accessTokenFor(session, resource)).rejects.toMatchObject({
      code: "config_invalid",
    });
  });

  it("is refused when the new token does not name the API", async () => {
    await using app = await application("zitadel", {
      sessionSource: stored(),
      // The mock server is read as a server with RFC 8707, not as ZITADEL v4.
      dialect: new ZitadelV5Dialect(),
    });
    const other = ZitadelResourceUrl.from("https://payroll.example.com");
    const session = await sessionOf(app, await logInWith(app, { resources: [other] }));
    await expect(app.auth.tokens.accessTokenFor(session, other)).rejects.toMatchObject({
      code: "token_invalid",
    });
  });
});
