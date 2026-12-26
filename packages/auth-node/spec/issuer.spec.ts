import { application, server } from "./fixture.ts";

describe("the issuer", () => {
  it("is refused when the document names another one", async () => {
    await using app = await application(`${server}/zitadel/`.replace("127.0.0.1", "localhost"));
    await expect(app.auth.ready()).rejects.toHaveProperty("code", "issuer_mismatch");
  });
});
