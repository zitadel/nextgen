import { afterEach, describe, expect, it, vi } from "vitest";

import { createZitadelResource, ZitadelUnauthorized } from "../index";
import { fakeProject, withToken } from "./testing";

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("verify", () => {
  it("says who called with a token for this API", async () => {
    const project = fakeProject();
    const zitadel = createZitadelResource({ issuer: project.issuer, resource: project.resource });

    const caller = await zitadel.verify(withToken(project.resource, project.token()));

    expect(caller).toEqual({
      userId: "user_1",
      clientId: "https://agent.example/client.json",
      scopes: ["orders.read", "refunds.write"],
      token: expect.any(String),
    });
  });

  it("reads the actor and the delegation of a token issued to an agent acting for a user", async () => {
    const project = fakeProject();
    const zitadel = createZitadelResource({ issuer: project.issuer, resource: project.resource });
    const act = { sub: "agent_1" };

    const caller = await zitadel.verify(
      withToken(project.resource, project.token({ act, delegation_id: "dlg_1" })),
    );

    expect(caller.act).toEqual(act);
    expect(caller.delegationId).toBe("dlg_1");
  });

  it("reads the application's own id of the user", async () => {
    const project = fakeProject();
    const zitadel = createZitadelResource({ issuer: project.issuer, resource: project.resource });

    const caller = await zitadel.verify(
      withToken(project.resource, project.token({ app_sub: "cus_42" })),
    );

    expect(caller.appUserId).toBe("cus_42");
  });

  it("accepts the back-channel issuer that client credentials tokens carry, read off the metadata", async () => {
    const project = fakeProject();
    const zitadel = createZitadelResource({
      issuer: `${project.issuer}/`,
      resource: project.resource,
    });

    const caller = await zitadel.verify(
      withToken(project.resource, project.token({ iss: project.backChannel, sub: "client_1" })),
    );

    expect(caller.userId).toBe("client_1");
    expect(project.fetched).toEqual([
      expect.stringContaining("/.well-known/oauth-authorization-server/oauth/"),
      `${project.backChannel}/jwks`,
    ]);
  });

  it("reads the metadata and the keys once", async () => {
    const project = fakeProject();
    const zitadel = createZitadelResource({ issuer: project.issuer, resource: project.resource });

    await zitadel.verify(withToken(project.resource, project.token()));
    await zitadel.verify(withToken(project.resource, project.token()));

    expect(project.fetched).toHaveLength(2);
  });

  const refusals: ReadonlyArray<
    [string, (project: ReturnType<typeof fakeProject>) => Request, boolean]
  > = [
    ["no Authorization header", (p) => withToken(p.resource), false],
    [
      "another scheme",
      (p) => new Request(p.resource, { headers: { authorization: `Basic ${p.token()}` } }),
      true,
    ],
    [
      "a token for another API",
      (p) => withToken(p.resource, p.token({ aud: ["https://shop.test/admin"] })),
      true,
    ],
    [
      "another issuer",
      (p) => withToken(p.resource, p.token({ iss: "https://evil.test/oauth/proj_1" })),
      true,
    ],
    [
      "an expired token",
      (p) => withToken(p.resource, p.token({ exp: Math.floor(Date.now() / 1000) - 60 })),
      true,
    ],
    ["an ID token", (p) => withToken(p.resource, p.token({}, { typ: "JWT" })), true],
    ["a token signed by another key", (p) => withToken(p.resource, p.token({}, {}, true)), true],
    [
      "a token without client_id",
      (p) => withToken(p.resource, p.token({ client_id: undefined })),
      true,
    ],
    ["an opaque token", (p) => withToken(p.resource, "not-a-jwt"), true],
  ];
  it.each(refusals)("refuses %s", async (_name, request, presented) => {
    const project = fakeProject();
    const zitadel = createZitadelResource({ issuer: project.issuer, resource: project.resource });

    const refused = zitadel.verify(request(project));

    await expect(refused).rejects.toBeInstanceOf(ZitadelUnauthorized);
    await expect(refused).rejects.toMatchObject({ presented });
  });

  it("throws an outage, not ZitadelUnauthorized, when the issuer's metadata cannot be read, and reads it again next time", async () => {
    const project = fakeProject({ metadataStatus: 503 });
    const zitadel = createZitadelResource({ issuer: project.issuer, resource: project.resource });

    const failed = zitadel.verify(withToken(project.resource, project.token()));
    await expect(failed).rejects.toThrow(/answered 503/);
    await expect(failed).rejects.not.toBeInstanceOf(ZitadelUnauthorized);
    await expect(zitadel.verify(withToken(project.resource, project.token()))).rejects.toThrow(
      /503/,
    );
    expect(project.fetched).toHaveLength(2);
  });
});

describe("unauthorized", () => {
  const zitadel = createZitadelResource({
    issuer: "https://auth.shop.test/oauth/proj_1",
    resource: "https://shop.test/mcp",
    scopes: ["orders.read", "refunds.write"],
  });

  it("answers 401 with the metadata URL and the API's scopes", () => {
    const response = zitadel.unauthorized();

    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toBe(
      'Bearer resource_metadata="https://shop.test/.well-known/oauth-protected-resource/mcp", scope="orders.read refunds.write"',
    );
  });

  it("answers 403 for a missing scope", () => {
    const response = zitadel.unauthorized({ scope: "refunds.write", error: "insufficient_scope" });

    expect(response.status).toBe(403);
    expect(response.headers.get("www-authenticate")).toBe(
      'Bearer resource_metadata="https://shop.test/.well-known/oauth-protected-resource/mcp", error="insufficient_scope", scope="refunds.write"',
    );
  });
});

describe("metadata", () => {
  it("is the RFC 9728 document of the API", () => {
    const zitadel = createZitadelResource({
      issuer: "https://auth.shop.test/oauth/proj_1/",
      resource: "https://shop.test/mcp",
      scopes: ["orders.read"],
      name: "Shop support",
    });

    expect(zitadel.metadata()).toEqual({
      resource: "https://shop.test/mcp",
      authorization_servers: ["https://auth.shop.test/oauth/proj_1"],
      bearer_methods_supported: ["header"],
      scopes_supported: ["orders.read"],
      resource_name: "Shop support",
    });
  });

  it.each([
    ["https://shop.test/mcp", "https://shop.test/.well-known/oauth-protected-resource/mcp"],
    ["https://shop.test/", "https://shop.test/.well-known/oauth-protected-resource"],
    ["https://shop.test", "https://shop.test/.well-known/oauth-protected-resource"],
  ])("serves the metadata of %s at %s", (resource, url) => {
    expect(createZitadelResource({ issuer: "https://a.test", resource }).metadataUrl()).toBe(url);
  });
});
