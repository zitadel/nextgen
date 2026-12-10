import { describe, expect, it } from "vitest";

import {
  ACCOUNT_TTL_SECONDS,
  cookieValue,
  openAccount,
  sealAccount,
  sessionSecret,
} from "./account";

const SECRET = "test-secret";
const NOW = Date.UTC(2026, 11, 10, 7, 0, 0);

describe("Shop's own session cookie", () => {
  it("opens what it sealed, until it expires", async () => {
    const value = await sealAccount("u_8812", SECRET, NOW);
    expect(await openAccount(value, SECRET, NOW)).toEqual({
      userId: "u_8812",
      expiresAt: NOW / 1000 + ACCOUNT_TTL_SECONDS,
    });
    expect(await openAccount(value, SECRET, NOW + ACCOUNT_TTL_SECONDS * 1000)).toBeUndefined();
  });

  it("refuses a cookie signed with another key or changed in the browser", async () => {
    const value = await sealAccount("u_8812", SECRET, NOW);
    expect(await openAccount(value, "other", NOW)).toBeUndefined();
    const [, signature] = value.split(".");
    const forged = `${Buffer.from(JSON.stringify({ sub: "u_8813", exp: NOW / 1000 + 60 })).toString("base64url")}.${signature}`;
    expect(await openAccount(forged, SECRET, NOW)).toBeUndefined();
  });

  it("refuses what is not a cookie it made", async () => {
    for (const value of [undefined, "", "a", "a.b.c", "!!!.???"]) {
      expect(await openAccount(value, SECRET, NOW)).toBeUndefined();
    }
  });

  it("takes the deployment's key, else a development one", () => {
    expect(sessionSecret({ SHOP_SESSION_SECRET: "k" })).toBe("k");
    expect(sessionSecret({})).toMatch(/dev/);
  });

  it("reads one cookie from a Cookie header", () => {
    expect(cookieValue("a=1; shop_account=x.y; b=2", "shop_account")).toBe("x.y");
    expect(cookieValue(null, "shop_account")).toBeUndefined();
  });
});
