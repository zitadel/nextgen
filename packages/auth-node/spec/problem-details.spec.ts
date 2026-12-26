import { ZitadelResourceUrl, ZitadelRole } from "../src/identifier/identifiers.ts";
import { api, application } from "./fixture.ts";

describe("a refusal of an API", () => {
  it("is a problem document when the API asks for it", async () => {
    await using app = await application("zitadel");
    const resource = app.auth.resource(ZitadelResourceUrl.from(api), {
      problemDetails: true,
      roles: [ZitadelRole.from("owner")],
    });
    app.protect("/api", resource.guard());
    const response = await fetch(`${app.url}/api`);
    expect(response.status).toBe(401);
    expect(response.headers.get("content-type")).toContain("application/problem+json");
    expect(response.headers.get("www-authenticate")).toContain("Bearer");
  });
});
