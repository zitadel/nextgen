import { ZitadelFakeIssuer } from "../../src/node/fake-issuer.ts";

describe("ZitadelFakeIssuer.listen", () => {
  it("answers on its own port until it is closed", async () => {
    const issuer = await ZitadelFakeIssuer.listen();
    const url = `${issuer.issuer}/.well-known/openid-configuration`;
    await expect((await fetch(url)).json()).resolves.toMatchObject({ issuer: issuer.issuer });
    await issuer[Symbol.asyncDispose]();
    await expect(fetch(url)).rejects.toThrow("fetch failed");
  });
});

describe("a listening issuer", () => {
  it("signs tokens that an application with the system time accepts", async () => {
    await using issuer = await ZitadelFakeIssuer.listen();
    const [, payload = ""] = (await issuer.token()).split(".");
    const { exp } = JSON.parse(atob(payload.replace(/-/g, "+").replace(/_/g, "/")));
    expect(exp).toBeGreaterThan(Date.now() / 1000);
  });

  it("can move its clock forward", async () => {
    await using issuer = await ZitadelFakeIssuer.listen();
    issuer.clock.advance(3600);
    expect(issuer.clock.now().getTime()).toBeGreaterThan(Date.now() + 3_500_000);
  });
});
