import { application, server } from "./fixture.ts";

describe("the issuer", () => {
  it("is a configuration error when it differs by a trailing slash", async () => {
    await using app = await application(`${server}/zitadel/`.replace("127.0.0.1", "localhost"));
    await expect(app.auth.ready()).rejects.toHaveProperty("code", "config_invalid");
  });
});
