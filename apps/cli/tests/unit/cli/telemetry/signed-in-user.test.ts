import { createHash } from "node:crypto";

import { describe, expect } from "vitest";

import { SignedInUser } from "@/cli/telemetry/signed-in-user";
import { userHash } from "@/lib/telemetry/dimensions/user-hash";
import { it } from "@tests/fixtures";
import { writeSignIn } from "@tests/helpers/sign-in";

/** The server a test signs in to. */
const SERVER = "https://zitadel.example";

/** The user id a test stores. */
const USER_ID = "user_dev";

describe("SignedInUser", () => {
  it("is the SHA-256 of the user id of the sign-in kept for the server", async ({ dir }) => {
    await writeSignIn(dir, SERVER, USER_ID);

    const hash = userHash.value(SignedInUser.at(SERVER, { XDG_CONFIG_HOME: dir }).id() ?? "");

    expect(hash).toBe(createHash("sha256").update(USER_ID).digest("hex"));
  });

  it("is undefined when no sign-in is kept for the server", ({ dir }) => {
    expect(SignedInUser.at(SERVER, { XDG_CONFIG_HOME: dir }).id()).toBeUndefined();
  });

  it("is undefined when the stored user id is empty", async ({ dir }) => {
    await writeSignIn(dir, SERVER, "");

    expect(SignedInUser.at(SERVER, { XDG_CONFIG_HOME: dir }).id()).toBeUndefined();
  });

  it("is undefined when the stored user id is only whitespace", async ({ dir }) => {
    await writeSignIn(dir, SERVER, "   ");

    expect(SignedInUser.at(SERVER, { XDG_CONFIG_HOME: dir }).id()).toBeUndefined();
  });
});
