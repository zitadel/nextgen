import { describe, expect, it } from "vitest";

import { guardRoute } from "../../session.js";

describe("guardRoute() on a server", () => {
  it("signedIn throws an error that says the session is read in the browser", async () => {
    await expect(guardRoute("signedIn", { options: {}, url: "/profile" })).rejects.toMatchObject({
      code: "E_ZITADEL_GUARD_SERVER_RENDER",
      message: expect.stringMatching(/cannot protect "\/profile" during server rendering/),
    });
  });

  it("signedOut opens the page", async () => {
    await expect(guardRoute("signedOut", { options: {}, url: "/login" })).resolves.toEqual({
      action: "open",
    });
  });
});
