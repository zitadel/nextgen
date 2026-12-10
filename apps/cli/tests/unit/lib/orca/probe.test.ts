import { chmod, mkdir, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect } from "vitest";

import { Folder } from "@/lib/folder";
import { probe } from "@/lib/orca/probe";
import { it } from "@tests/fixtures";

describe("probe", () => {
  it("answers undefined for nothing there", async ({ dir }) => {
    expect(await probe(Folder.of(dir), "missing/file.ts")).toBeUndefined();
  });

  it.skipIf(process.platform === "win32")(
    "follows a folder that is a link out of the project",
    async ({ dir }) => {
      await mkdir(join(dir, "shared", "app"), { recursive: true });
      await mkdir(join(dir, "project"));
      await symlink(join(dir, "shared"), join(dir, "project", "src"));

      expect(await probe(Folder.of(join(dir, "project")), "src/app")).toMatchObject({
        isDirectory: true,
      });
    },
  );

  it.skipIf(process.platform === "win32")("answers undefined for a link loop", async ({ dir }) => {
    await symlink(join(dir, "b"), join(dir, "a"));
    await symlink(join(dir, "a"), join(dir, "b"));

    expect(await probe(Folder.of(dir), "a/file.ts")).toBeUndefined();
  });

  it.skipIf(process.platform === "win32" || process.getuid?.() === 0)(
    "answers undefined for a path that may not be looked at",
    async ({ dir }) => {
      await mkdir(join(dir, "locked"));
      await writeFile(join(dir, "locked", "middleware.ts"), "");
      await chmod(join(dir, "locked"), 0o000);

      const entry = await probe(Folder.of(dir), "locked/middleware.ts");
      await chmod(join(dir, "locked"), 0o755);

      expect(entry).toBeUndefined();
    },
  );
});
