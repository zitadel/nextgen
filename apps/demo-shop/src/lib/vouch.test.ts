import { describe, expect, it } from "vitest";

import { ACCOUNT_COOKIE, sealAccount } from "./account";
import { shopVouch } from "./vouch";

const SECRET = "test-session-secret";

const request = (cookie?: string): Request =>
  new Request("https://shop.example.com/__nextgen/api/v1/flows", {
    method: "POST",
    headers: cookie ? { cookie } : {},
  });

describe("Shop's vouch", () => {
  it("vouches for the user signed in with Shop's own password, by Shop's id", async () => {
    const sealed = await sealAccount("u_8812", SECRET);
    await expect(
      shopVouch(request(`other=1; ${ACCOUNT_COOKIE}=${encodeURIComponent(sealed)}`), SECRET),
    ).resolves.toEqual({ id: "u_8812", email: "ana@example.com", name: "Ana Lima" });
  });

  it("vouches for no one without a valid Shop session", async () => {
    await expect(shopVouch(request(), SECRET)).resolves.toBeNull();
    const forged = await sealAccount("u_8812", "another-secret");
    await expect(shopVouch(request(`${ACCOUNT_COOKIE}=${forged}`), SECRET)).resolves.toBeNull();
    const unknown = await sealAccount("u_0000", SECRET);
    await expect(shopVouch(request(`${ACCOUNT_COOKIE}=${unknown}`), SECRET)).resolves.toBeNull();
  });
});
