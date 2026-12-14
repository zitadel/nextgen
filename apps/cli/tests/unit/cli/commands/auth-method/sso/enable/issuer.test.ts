import { writeFile } from "node:fs/promises";
import { join } from "node:path";

import { beforeEach, describe, expect, vi } from "vitest";

import { ReadIssuer } from "@/cli/commands/auth-method/sso/enable/steps/read-issuer";
import { ZitadelError } from "@/lib/errors";

import { it } from "@tests/fixtures";
import { makeProject, setUpProject } from "@tests/helpers/local-project";
import { rejectionOf } from "@tests/helpers/thrown-value";
import { Folder } from "@/lib/folder";

/**
 * The origin a set-up Project's app serves from.
 */
const ISSUER = "http://localhost:3000";

beforeEach(() => {
  vi.stubEnv("ZITADEL_ISSUER", "");
});

describe("ReadIssuer", () => {
  it("is the issuer the Project's environment file names", async ({ dir }) => {
    const cwd = await setUpProject(dir);
    await writeFile(join(cwd, ".env.local"), `ZITADEL_ISSUER=${ISSUER}\n`);

    const { issuer } = await new ReadIssuer({ folder: Folder.of(cwd), env: process.env }).run({
      flags: { server: undefined, env: undefined, envFile: undefined },
    });

    expect(issuer).toBe(ISSUER);
  });

  it("refuses a Project that was never created, with the next move", async ({ dir }) => {
    const cwd = await makeProject(dir);

    const error = await rejectionOf(() => {
      return new ReadIssuer({ folder: Folder.of(cwd), env: process.env }).run({
        flags: { server: undefined, env: undefined, envFile: undefined },
      });
    });

    expect(error).toBeInstanceOf(ZitadelError);
    expect(error).toMatchObject({
      code: "E_VALIDATION",
      message: "This project has no development issuer",
      hint: "Create the project first, or set ZITADEL_ISSUER to the origin your app serves from.",
      nextCommands: [{ id: "project:create", flags: { origin: "<url>" } }],
    });
  });
});
