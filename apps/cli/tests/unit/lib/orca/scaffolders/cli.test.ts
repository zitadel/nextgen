import { mkdir, readdir, readFile, writeFile } from "node:fs/promises";
import { basename, join } from "node:path";

import { describe, expect, vi } from "vitest";

import { AbstractCLIScaffolder } from "@/lib/orca/scaffolders/cli";
import type { NodeEngines } from "@/lib/orca/scaffolders/node-engines";
import { it } from "@tests/fixtures";
import { SUPPORTED_NODE } from "@tests/helpers/node-engines";
import { Folder } from "@/lib/folder";

vi.mock("execa", () => ({ execaSync: vi.fn(() => ({ failed: true, stdout: "" })) }));

/** Records where the framework CLI ran and writes a small app there, as it would. */
class RecordingScaffolder extends AbstractCLIScaffolder {
  readonly displayName = "Recording";
  readonly supportedFrameworks: ReadonlyArray<string> = ["recording"];
  readonly nodeEngines: NodeEngines = {
    label: "recording-cli",
    spec: "recording-cli@1.0.0",
    fallback: ">=20",
    enforcement: "warn",
  };
  readonly ranIn: string[] = [];

  protected async create(folder: Folder): Promise<void> {
    const cwd = folder.rootDir;
    this.ranIn.push(cwd);
    await mkdir(join(cwd, "app"));
    await writeFile(join(cwd, "app", "page.tsx"), "page\n");
    await writeFile(join(cwd, "package.json"), "{}\n");
  }
}

/** The same scaffolder for a framework CLI that accepts any folder name. */
class AnyFolderScaffolder extends RecordingScaffolder {
  protected override readonly requiresValidFolderName = false;
}

/**
 * Makes a folder with the given name inside a directory.
 *
 * @param parent - The directory to make it in.
 * @param name - The folder's name.
 * @returns The folder's path.
 */
async function folderNamed(parent: string, name: string): Promise<string> {
  const cwd = join(parent, name);
  await mkdir(cwd);
  return cwd;
}

describe("AbstractCLIScaffolder", () => {
  describe("in a folder whose name is a valid package name", () => {
    it("runs the framework CLI in the folder itself", async ({ dir }) => {
      const cwd = await folderNamed(dir, "my-app");
      const scaffolder = new RecordingScaffolder(SUPPORTED_NODE);

      await scaffolder.scaffold(Folder.of(cwd), "recording");

      expect(scaffolder.ranIn).toEqual([cwd]);
      expect((await readdir(cwd)).sort()).toEqual(["app", "package.json"]);
    });
  });

  describe("in a folder whose name is not a valid package name", () => {
    it("runs the framework CLI in a subfolder named as a valid package name", async ({ dir }) => {
      const cwd = await folderNamed(dir, "tmp.w4SK1wDYDb");
      const scaffolder = new RecordingScaffolder(SUPPORTED_NODE);

      await scaffolder.scaffold(Folder.of(cwd), "recording");

      expect(scaffolder.ranIn.map((ran) => basename(ran))).toEqual(["tmp-w4sk1wdydb"]);
    });

    it("moves what the framework CLI created up into the folder", async ({ dir }) => {
      const cwd = await folderNamed(dir, "tmp.w4SK1wDYDb");

      await new RecordingScaffolder(SUPPORTED_NODE).scaffold(Folder.of(cwd), "recording");

      expect((await readdir(cwd)).sort()).toEqual(["app", "package.json"]);
      expect(await readFile(join(cwd, "app", "page.tsx"), "utf8")).toBe("page\n");
    });

    it("cuts the subfolder's name to npm's 214 characters", async ({ dir }) => {
      const cwd = await folderNamed(dir, `${"a".repeat(215)}.`);
      const scaffolder = new RecordingScaffolder(SUPPORTED_NODE);

      await scaffolder.scaffold(Folder.of(cwd), "recording");

      expect(scaffolder.ranIn.map((ran) => basename(ran))).toEqual(["a".repeat(214)]);
    });

    it("falls back to app when nothing of the name is usable", async ({ dir }) => {
      const cwd = await folderNamed(dir, "__");
      const scaffolder = new RecordingScaffolder(SUPPORTED_NODE);

      await scaffolder.scaffold(Folder.of(cwd), "recording");

      expect(scaffolder.ranIn.map((ran) => basename(ran))).toEqual(["app"]);
    });

    it("does not use a subfolder when the scaffolder takes any folder name", async ({ dir }) => {
      const cwd = await folderNamed(dir, "tmp.w4SK1wDYDb");
      const scaffolder = new AnyFolderScaffolder(SUPPORTED_NODE);

      await scaffolder.scaffold(Folder.of(cwd), "recording");

      expect(scaffolder.ranIn).toEqual([cwd]);
    });
  });
});
