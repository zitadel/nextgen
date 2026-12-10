import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { packageRoot } from "../../src/paths.ts";
import {
  claimUrlOf,
  exportedStores,
  exportedUsers,
  ignoredByGit,
  importBody,
  SHOP_USERS,
  secretInWorkspace,
  storeRelations,
  withStoreRefunds,
} from "./on-ramp-steps.ts";
import { shopApplication, STORE_REFUND_ACTION } from "../../src/shop-application.ts";

describe("the on-ramp's host steps", () => {
  it("find the project secret in the app's env file, and whether git ignores it", () => {
    const workspace = mkdtempSync(join(tmpdir(), "onramp-"));
    expect(secretInWorkspace(workspace)).toBeUndefined();
    execFileSync("git", ["init", "-q", workspace]);
    writeFileSync(join(workspace, ".gitignore"), ".env*.local\n");
    writeFileSync(join(workspace, ".env.local"), 'OTHER=1\nZITADEL_PROJECT_SECRET="ps_abc"\n');
    expect(secretInWorkspace(workspace)).toEqual({ file: ".env.local", secret: "ps_abc" });
    expect(ignoredByGit(workspace, ".env.local")).toBe(true);
    writeFileSync(join(workspace, ".env"), "ZITADEL_PROJECT_SECRET=ps_def\n");
    expect(ignoredByGit(workspace, ".env")).toBe(false);
  });

  it("import Shop's export with its hashes, linked by Shop's ids (on-ramp §3)", () => {
    const body = importBody(exportedUsers());
    expect(body.source).toBe("shop");
    expect(body.users.map((user) => user.id)).toEqual(["u_8812", "u_8813", "u_8814"]);
    expect(body.users[1]).not.toHaveProperty("schema");
    expect(body.users[1]).toMatchObject({
      attributes: { email: "ben@example.com", name: "Ben Okafor" },
      email_verified: true,
      password: { encoded_hash: expect.stringMatching(/^\$2a\$10\$/) },
    });
  });

  it("read the claim link from claim.required's details (on-ramp §1)", () => {
    const link = "https://cloud.example.com/console/claim?project_id=proj_1&challenge_id=ch_1";
    const nested = JSON.stringify({
      code: "claim.required",
      details: {
        details: { claim_url: link, challenge_id: "ch_1", expires_at: "2026-12-24T00:00:00Z" },
      },
    });
    expect(claimUrlOf(nested)).toBe(link);
    expect(claimUrlOf(`refused: ${nested.replaceAll("&", "\\u0026")}`)).toBe(link);
    expect(claimUrlOf("forbidden")).toBeUndefined();
  });

  it("export the same users and hashes as Shop's own table", () => {
    const table = readFileSync(join(packageRoot, "../demo-shop/src/lib/users.ts"), "utf8");
    for (const user of exportedUsers()) {
      expect(table).toContain(`id: "${user.id}"`);
      expect(table).toContain(`email: "${user.email}"`);
      expect(table).toContain(`passwordHash: "${user.password_hash}"`);
      const known = Object.values(SHOP_USERS).find((entry) => entry.id === user.id);
      expect(table).toContain(`// ${known?.password}`);
    }
  });

  it("export the same stores and orders as Shop's own store", () => {
    const store = readFileSync(join(packageRoot, "../demo-shop/src/lib/store.ts"), "utf8");
    const exported = exportedStores();
    for (const entry of exported.stores) {
      const managers = entry.managers.map((manager) => `"${manager.id}"`).join(", ");
      expect(store).toContain(
        `{ id: "${entry.id}", name: "${entry.name}", managers: [${managers}] }`,
      );
    }
    for (const order of exported.orders.filter((entry) => entry.customer === "u_8812")) {
      expect(store).toContain(
        `{ storeId: "${order.store}", item: "${order.item}", amount: ${order.amount} }`,
      );
    }
    expect(exported.orders.map((order) => order.id)).toContain("ord_8814_3");
    const users = exportedUsers();
    for (const manager of exported.stores.flatMap((entry) => entry.managers)) {
      expect(users.find((user) => user.id === manager.id)?.email).toBe(manager.email);
    }
  });

  it("write each store's managers by their Zitadel id, and each order's store (on-ramp §5)", () => {
    const writes = storeRelations(exportedStores(), (email) => `user_${email.split("@")[0]}`);
    expect(writes).toContainEqual({
      object: "store:s1",
      relation: "manager",
      subject: "user:user_cara",
    });
    expect(writes).toContainEqual({
      object: "order:ord_8812_3",
      relation: "store",
      subject: "store:s2",
    });
    expect(writes).toHaveLength(1 + 9);
  });

  it("add the store refund action to Shop's MCP API once", () => {
    const once = withStoreRefunds(shopApplication("http://localhost:3003"));
    const twice = withStoreRefunds(once);
    const actions = (twice.apis as Array<{ actions: Array<{ name: string }> }>)[0]?.actions;
    expect(actions?.map((action) => action.name)).toEqual([
      "refund.create",
      STORE_REFUND_ACTION.name,
    ]);
  });
});
