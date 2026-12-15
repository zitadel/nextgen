import { rename, symlink } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect } from "vitest";

import { SignedInUser } from "@/cli/telemetry/signed-in-user";
import { SignInStore, signInsPath } from "@/lib/sign-in/store";
import { telemetryConfigDir } from "@/lib/telemetry/identity";
import { it as fixtures } from "@tests/fixtures";
import { aSignIn } from "@tests/helpers/sign-in";

/** The server a test signs in to. */
const SERVER = "https://zitadel.example";

/** The user id a test stores. */
const USER_ID = "user_dev";

/**
 * The sign-in file of the test's config home, where the CLI keeps the sign-ins.
 */
const it = fixtures.extend<{ signIns: SignInStore }>({
  signIns: async ({ dir }, use) => {
    const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: dir });
    if (configDir === undefined) {
      throw new Error("the test's config home does not resolve");
    }
    await use(new SignInStore(signInsPath(configDir)));
  },
});

describe("SignedInUser", () => {
  it("is the user id of the sign-in kept for the server", async ({ dir, signIns }) => {
    await signIns.write(SERVER, aSignIn({ user_id: USER_ID }));

    expect(SignedInUser.at(SERVER, { XDG_CONFIG_HOME: dir }).id()).toBe(USER_ID);
  });

  it("is undefined when no sign-in is kept for the server", ({ dir }) => {
    expect(SignedInUser.at(SERVER, { XDG_CONFIG_HOME: dir }).id()).toBeUndefined();
  });

  it("is undefined when the stored user id is empty", async ({ dir, signIns }) => {
    await signIns.write(SERVER, aSignIn({ user_id: "" }));

    expect(SignedInUser.at(SERVER, { XDG_CONFIG_HOME: dir }).id()).toBeUndefined();
  });

  it.skipIf(process.platform === "win32")(
    "is undefined when the sign-in file is a link to another file",
    async ({ dir, signIns }) => {
      await signIns.write(SERVER, aSignIn({ user_id: USER_ID }));
      const path = signInsPath(telemetryConfigDir({ XDG_CONFIG_HOME: dir }) ?? dir);
      await rename(path, join(dir, "elsewhere.json"));
      await symlink(join(dir, "elsewhere.json"), path);

      expect(SignedInUser.at(SERVER, { XDG_CONFIG_HOME: dir }).id()).toBeUndefined();
    },
  );

  it("is undefined when the stored user id is only whitespace", async ({ dir, signIns }) => {
    await signIns.write(SERVER, aSignIn({ user_id: "   " }));

    expect(SignedInUser.at(SERVER, { XDG_CONFIG_HOME: dir }).id()).toBeUndefined();
  });
});
