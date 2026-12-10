import { existsSync } from "node:fs";
import { mkdir, readdir, readFile, realpath, rm, stat, symlink, writeFile } from "node:fs/promises";
import { basename, dirname, join } from "node:path";

import { describe, expect } from "vitest";

import { ScaffoldWorkspace } from "@/lib/orca/scaffold-workspace";
import { it } from "@tests/fixtures";
import { rejectionOf } from "@tests/helpers/thrown-value";
import { Folder } from "@/lib/folder";

async function aProjectHolding(dir: string, files: Record<string, string>): Promise<string> {
  const cwd = join(dir, "app");
  await mkdir(cwd, { recursive: true });
  for (const [name, text] of Object.entries(files)) {
    await writeFile(join(cwd, name), text);
  }
  return cwd;
}

describe("ScaffoldWorkspace", () => {
  it("is not opened for an empty project", async ({ dir }) => {
    expect(await ScaffoldWorkspace.open(Folder.of(join(dir, "app")), [])).toBeUndefined();
  });

  it("runs in an empty directory named as the project is, beside it", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, { "a.txt": "x" });

    const workspace = await ScaffoldWorkspace.open(Folder.of(cwd), ["a.txt"]);

    expect(basename(workspace?.work.rootDir ?? "")).toBe("app");
    expect(dirname(dirname(dirname(workspace?.work.rootDir ?? "")))).toBe(await realpath(dir));
    expect(await readdir(workspace?.work.rootDir ?? "")).toEqual([]);
  });

  it("moves in what the scaffold made, backs up what it replaced, and restores it", async ({
    dir,
  }) => {
    const cwd = await aProjectHolding(dir, { "keep.txt": "kept", "clash.txt": "mine" });
    const workspace = await ScaffoldWorkspace.open(Folder.of(cwd), ["keep.txt", "clash.txt"]);
    await writeFile(join(workspace?.work.rootDir ?? "", "clash.txt"), "theirs");
    await writeFile(join(workspace?.work.rootDir ?? "", "new.txt"), "new");

    await workspace?.moveInto();

    expect(await readFile(join(cwd, "keep.txt"), "utf8")).toBe("kept");
    expect(await readFile(join(cwd, "clash.txt"), "utf8")).toBe("theirs");
    expect(await readFile(join(cwd, "new.txt"), "utf8")).toBe("new");
    expect(await workspace?.replaced()).toEqual(["clash.txt"]);

    await workspace?.restoreInto();
    await workspace?.drop();

    expect(await readFile(join(cwd, "clash.txt"), "utf8")).toBe("mine");
    expect(await readdir(dir)).toEqual(["app"]);
  });

  it("merges the replaced .gitignore rules into the scaffold's", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, { ".gitignore": ".zitadel/local/\n" });
    const workspace = await ScaffoldWorkspace.open(Folder.of(cwd), [".gitignore"]);
    await writeFile(join(workspace?.work.rootDir ?? "", ".gitignore"), "node_modules\n");

    await workspace?.moveInto();

    expect(await readFile(join(cwd, ".gitignore"), "utf8")).toBe("node_modules\n.zitadel/local/\n");
  });

  it("backs up a link whose target is missing instead of overwriting it", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, {});
    await symlink(join(dir, "missing"), join(cwd, ".env"));
    const workspace = await ScaffoldWorkspace.open(Folder.of(cwd), [".env"]);
    await writeFile(join(workspace?.work.rootDir ?? "", ".env"), "theirs");

    await workspace?.moveInto();

    expect(await workspace?.replaced()).toEqual([".env"]);
  });

  it.skipIf(process.platform === "win32")(
    "merges nothing from a .gitignore that is a link, so a file beside the project stays out",
    async ({ dir }) => {
      const cwd = await aProjectHolding(dir, {});
      await mkdir(join(dir, "ssh"));
      await writeFile(join(dir, "ssh/id_rsa"), "PRIVATE-KEY-LINE\n");
      await symlink("../../ssh/id_rsa", join(cwd, ".gitignore"));
      const workspace = await ScaffoldWorkspace.open(Folder.of(cwd), [".gitignore"]);
      await writeFile(join(workspace?.work.rootDir ?? "", ".gitignore"), "node_modules\n");

      await workspace?.moveInto();

      expect(await readFile(join(cwd, ".gitignore"), "utf8")).toBe("node_modules\n");
    },
  );

  it("puts back a folder the scaffold replaced", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, {});
    await mkdir(join(cwd, "src"));
    await writeFile(join(cwd, "src/old.txt"), "original");
    const workspace = await ScaffoldWorkspace.open(Folder.of(cwd), ["src"]);
    await mkdir(join(workspace?.work.rootDir ?? "", "src"));
    await writeFile(join(workspace?.work.rootDir ?? "", "src/new.txt"), "scaffolded");
    await workspace?.moveInto();

    await workspace?.restoreInto();

    expect(await readFile(join(cwd, "src/old.txt"), "utf8")).toBe("original");
    expect(await readdir(join(cwd, "src"))).toEqual(["old.txt"]);
  });

  it("never replaces a .git the project holds", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, {});
    await mkdir(join(cwd, ".git"));
    await writeFile(join(cwd, ".git/HEAD"), "mine");
    const workspace = await ScaffoldWorkspace.open(Folder.of(cwd), [".git"]);
    await mkdir(join(workspace?.work.rootDir ?? "", ".git"));
    await writeFile(join(workspace?.work.rootDir ?? "", ".git/HEAD"), "theirs");

    await workspace?.moveInto();

    expect(await readFile(join(cwd, ".git/HEAD"), "utf8")).toBe("mine");
    expect(await workspace?.replaced()).toEqual([]);
  });

  it("fails when the scaffold removed the directory it ran in", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, { "a.txt": "x" });
    const workspace = await ScaffoldWorkspace.open(Folder.of(cwd), ["a.txt"]);
    await rm(workspace?.work.rootDir ?? "", { recursive: true });

    expect(
      await rejectionOf(() => {
        return workspace?.moveInto();
      }),
    ).toMatchObject({
      code: "E_NOT_FOUND",
      message: `The scaffold removed the folder it ran in: ${workspace?.work.rootDir}`,
    });
  });

  it.skipIf(process.platform === "win32")("keeps the backup to its owner", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, { "a.txt": "x" });
    const workspace = await ScaffoldWorkspace.open(Folder.of(cwd), ["a.txt"]);
    await writeFile(join(workspace?.work.rootDir ?? "", "a.txt"), "y");
    await workspace?.moveInto();

    const [entry] = (await readdir(dir)).filter((name) => {
      return name !== "app";
    });

    expect((await stat(join(dir, entry ?? "", "backup"))).mode & 0o777).toBe(0o700);
  });

  it.skipIf(process.platform === "win32")(
    "moves the scaffold into a project folder that is a link out of its parent",
    async ({ dir }) => {
      const real = await aProjectHolding(join(dir, "ext"), { "a.txt": "x" });
      await mkdir(join(dir, "work"));
      const cwd = join(dir, "work", "app");
      await symlink(real, cwd);
      const workspace = await ScaffoldWorkspace.open(Folder.of(cwd), ["a.txt"]);
      await writeFile(join(workspace?.work.rootDir ?? "", "new.txt"), "new");

      await workspace?.moveInto();
      await workspace?.drop();

      expect(await readFile(join(real, "new.txt"), "utf8")).toBe("new");
      expect(await readdir(join(dir, "work"))).toEqual(["app"]);
    },
  );

  it("backs up an entry that differs from the scaffold's only in case, when the volume ignores case", async ({
    dir,
  }) => {
    const cwd = await aProjectHolding(dir, { "readme.md": "mine" });
    const caseless = existsSync(join(cwd, "README.md"));
    const workspace = await ScaffoldWorkspace.open(Folder.of(cwd), ["readme.md"]);
    await writeFile(join(workspace?.work.rootDir ?? "", "README.md"), "theirs");

    await workspace?.moveInto();

    expect(await readFile(join(cwd, "README.md"), "utf8")).toBe("theirs");
    expect(await workspace?.replaced()).toEqual(caseless ? ["readme.md"] : []);
  });
});
