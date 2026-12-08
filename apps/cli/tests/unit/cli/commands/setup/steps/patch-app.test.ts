import { mkdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect } from "vitest";

import { PatchApp } from "@/cli/commands/setup/steps/patch-app";
import { warnings } from "@/lib/ui";
import { it } from "@tests/fixtures";
import { aPromptDeps } from "@tests/helpers/setup";

describe("PatchApp undo", () => {
  it("restores the credential files and warns when a marker cannot be removed", async ({ dir }) => {
    await mkdir(join(dir, "zitadel.json"));
    await writeFile(join(dir, "zitadel.json", "kept"), "x");
    await writeFile(join(dir, ".env.local"), "ZITADEL_PROJECT_ID=abandoned\n");

    await new PatchApp({ ...aPromptDeps(dir), force: false }).undo({
      patched: {
        dryRun: false,
        files: [],
        filesWritten: [],
        filesSkipped: [],
        depsAdded: [],
      },
      envFilesBefore: new Map([[".env.local", Buffer.from("EXISTING=1\n")]]),
      patching: undefined,
    });

    expect(await readFile(join(dir, ".env.local"), "utf8")).toBe("EXISTING=1\n");
    expect(warnings.take().join("\n")).toContain("Could not remove zitadel.json");
  });

  it("puts a credential file back byte for byte", async ({ dir }) => {
    const before = Buffer.from([0x41, 0x3d, 0xe9, 0x0a]);
    await writeFile(join(dir, ".env.local"), "ZITADEL_PROJECT_ID=abandoned\n");

    await new PatchApp({ ...aPromptDeps(dir), force: false }).undo({
      patched: {
        dryRun: false,
        files: [],
        filesWritten: [],
        filesSkipped: [],
        depsAdded: [],
      },
      envFilesBefore: new Map([[".env.local", before]]),
      patching: undefined,
    });

    expect(await readFile(join(dir, ".env.local"))).toEqual(before);
  });
});
