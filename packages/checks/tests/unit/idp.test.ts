import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { IdpDouble } from "../../src/idp";

describe("IdpDouble", () => {
  const ada = { sub: "ada", email: "ada@example.com" };
  let idp: IdpDouble;

  beforeEach(async () => {
    idp = new IdpDouble();
    await idp.start();
  });

  afterEach(() => idp.stop());

  /** Go there and back, and read who the ID token says came. */
  async function visit(more = ""): Promise<Record<string, unknown> | string | null> {
    const issuer = idp.issuer("google", "https://accounts.google.com");
    const authorize = `${issuer}/authorize?redirect_uri=http://localhost/callback&state=s${more}`;
    const back = await fetch(authorize, { redirect: "manual" });
    const { searchParams } = new URL(back.headers.get("location") ?? "");
    const code = searchParams.get("code");
    if (!code) {
      return searchParams.get("error");
    }
    const token = await fetch(`${issuer}/token`, {
      method: "POST",
      body: new URLSearchParams({ code }),
    });
    const { id_token } = (await token.json()) as { id_token: string };
    return JSON.parse(Buffer.from(id_token.split(".")[1] ?? "", "base64url").toString());
  }

  it("answers for whoever is queued, once", async () => {
    idp.enqueue("google", ada);

    expect(await visit()).toMatchObject(ada);
    expect(await visit()).toBe("access_denied");
  });

  it("signs the same person in again when asked to, and says when that was", async () => {
    idp.enqueue("google", ada);
    const first = await visit();
    expect(first).not.toHaveProperty("auth_time");
    expect(idp.askedAgain).toBe(0);

    expect(await visit("&max_age=0")).toMatchObject({ ...ada, auth_time: expect.any(Number) });
    expect(idp.askedAgain).toBe(1);

    idp.clear("google");
    expect(await visit("&max_age=0")).toBe("access_denied");
  });
});
