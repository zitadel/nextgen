import { readFile, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect } from "vitest";

import { SignInStore, type StoredSignIn } from "@/lib/sign-in/store";
import { it } from "@tests/fixtures";
import { scratchDir } from "@tests/fixtures/scratch";
import { rejectionOf } from "@tests/helpers/thrown-value";

const SIGN_IN: StoredSignIn = {
  issuer: "https://example.test",
  client_id: "https://example.test/cli-client.json",
  resource: "https://example.test/api/v1",
  token_endpoint: "https://example.test/oauth/token",
  access_token: "at_1",
  access_token_expires_at: "2030-01-01T00:00:00.000Z",
  scopes: [],
  user_id: "user_1",
  signed_in_at: "2026-01-01T00:00:00.000Z",
};

describe("SignInStore.write", () => {
  it("refuses to write the tokens through a link at the credentials file", async ({ dir }) => {
    const away = join(await scratchDir("zitadel-sign-in-store-"), "elsewhere.json");
    await writeFile(away, "{}\n");
    await symlink(away, join(dir, "credentials.json"));

    const error = await rejectionOf(() => {
      return new SignInStore(join(dir, "credentials.json")).write("https://example.test", SIGN_IN);
    });

    expect(error).toMatchObject({ code: "ELINK" });
  });

  it("leaves the file a link points at untouched when it refuses", async ({ dir }) => {
    const away = join(await scratchDir("zitadel-sign-in-store-"), "elsewhere.json");
    await writeFile(away, "{}\n");
    await symlink(away, join(dir, "credentials.json"));

    await rejectionOf(() => {
      return new SignInStore(join(dir, "credentials.json")).write("https://example.test", SIGN_IN);
    });

    expect(await readFile(away, "utf8")).toBe("{}\n");
  });
});
