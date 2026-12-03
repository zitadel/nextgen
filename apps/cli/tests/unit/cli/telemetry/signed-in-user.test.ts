import { createHash } from "node:crypto";
import { join } from "node:path";
import { writeFile } from "node:fs/promises";

import { describe, expect } from "vitest";

import { signedInUserHash } from "@/cli/telemetry/signed-in-user";
import { it } from "@tests/fixtures";

/** The server a test signs in to. */
const SERVER = "https://zitadel.example";

/** The user id a test stores. */
const USER_ID = "user_dev";

describe("signedInUserHash", () => {
  it("is the SHA-256 of the user id of the sign-in kept for the server", async ({ dir }) => {
    await writeFile(
      join(dir, "zitadel", "credentials.json"),
      JSON.stringify({ version: 1, servers: { [SERVER]: { user_id: USER_ID } } }),
      { flag: "w" },
    ).catch(async () => undefined);
    const env = { XDG_CONFIG_HOME: dir };

    const hash = signedInUserHash(env, SERVER);

    expect(hash).toBe(createHash("sha256").update(USER_ID).digest("hex"));
  });

  it("is undefined when no sign-in is kept for the server", ({ dir }) => {
    expect(signedInUserHash({ XDG_CONFIG_HOME: dir }, SERVER)).toBeUndefined();
  });
});
