import { mkdir, readdir, realpath, symlink } from "node:fs/promises";
import { basename, dirname, join } from "node:path";

import { describe, expect } from "vitest";

import { Folder } from "@/lib/folder";
import { ScaffoldWorkspace } from "@/lib/orca/scaffold-workspace";
import { it } from "@tests/fixtures";
import { rejectionOf } from "@tests/helpers/thrown-value";

async function aProjectHolding(dir: string, files: Record<string, string>): Promise<string> {
  const cwd = join(dir, "app");
  await Folder.create(cwd);
  for (const [name, text] of Object.entries(files)) {
    await new Folder(cwd).writeText(name, text);
  }
  return cwd;
}

describe("ScaffoldWorkspace", () => {
  it("is not opened for an empty project", async ({ dir }) => {
    expect(await ScaffoldWorkspace.open(join(dir, "app"), [])).toBeUndefined();
  });

  it("runs in an empty directory named as the project is, beside it", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, { "a.txt": "x" });

    const workspace = await ScaffoldWorkspace.open(cwd, ["a.txt"]);

    expect(basename(workspace?.work ?? "")).toBe("app");
    expect(dirname(dirname(dirname(workspace?.work ?? "")))).toBe(await realpath(dir));
    expect(await new Folder(workspace?.work ?? "").list(".")).toEqual([]);
  });

  it("moves in what the scaffold made, backs up what it replaced, and restores it", async ({
    dir,
  }) => {
    const cwd = await aProjectHolding(dir, { "keep.txt": "kept", "clash.txt": "mine" });
    const workspace = await ScaffoldWorkspace.open(cwd, ["keep.txt", "clash.txt"]);
    await new Folder(workspace?.work ?? "").writeText("clash.txt", "theirs");
    await new Folder(workspace?.work ?? "").writeText("new.txt", "new");

    await workspace?.moveInto();

    expect(await new Folder(cwd).readIfExists("keep.txt")).toBe("kept");
    expect(await new Folder(cwd).readIfExists("clash.txt")).toBe("theirs");
    expect(await new Folder(cwd).readIfExists("new.txt")).toBe("new");
    expect(await workspace?.replaced()).toEqual(["clash.txt"]);

    await workspace?.restoreInto();
    await workspace?.drop();

    expect(await new Folder(cwd).readIfExists("clash.txt")).toBe("mine");
    expect((await new Folder(dir).list(".")) ?? []).toEqual(["app"]);
  });

  it("merges the replaced .gitignore rules into the scaffold's", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, { ".gitignore": ".zitadel/local/\n" });
    const workspace = await ScaffoldWorkspace.open(cwd, [".gitignore"]);
    await new Folder(workspace?.work ?? "").writeText(".gitignore", "node_modules\n");

    await workspace?.moveInto();

    expect(await new Folder(cwd).readIfExists(".gitignore")).toBe(
      "node_modules\n.zitadel/local/\n",
    );
  });

  it.skipIf(process.platform === "win32")(
    "merges nothing from a .gitignore that is a link, so a file beside the project stays out",
    async ({ dir }) => {
      const cwd = await aProjectHolding(dir, {});
      await new Folder(dir).writeText("ssh/id_rsa", "PRIVATE-KEY-LINE\n");
      await symlink("../../ssh/id_rsa", join(cwd, ".gitignore"));
      const workspace = await ScaffoldWorkspace.open(cwd, [".gitignore"]);
      await new Folder(workspace?.work ?? "").writeText(".gitignore", "node_modules\n");

      await workspace?.moveInto();

      expect(await new Folder(cwd).readIfExists(".gitignore")).toBe("node_modules\n");
    },
  );

  it("backs up a link the scaffold replaces as the link itself", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, {});
    await symlink(join(dir, "missing"), join(cwd, ".env"));
    const workspace = await ScaffoldWorkspace.open(cwd, [".env"]);
    await new Folder(workspace?.work ?? "").writeText(".env", "theirs");

    await workspace?.moveInto();

    expect(await workspace?.replaced()).toEqual([".env"]);
  });

  it("puts back what the scaffold replaced", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, { "a.txt": "original" });
    const workspace = await ScaffoldWorkspace.open(cwd, ["a.txt"]);
    await new Folder(workspace?.work ?? "").writeText("a.txt", "scaffolded");
    await workspace?.moveInto();

    await workspace?.restoreInto();

    expect(await new Folder(cwd).readIfExists("a.txt")).toBe("original");
  });

  it("puts back a folder the scaffold replaced", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, {});
    await new Folder(cwd).mkdir("src");
    await new Folder(cwd).writeText("src/old.txt", "original");
    const workspace = await ScaffoldWorkspace.open(cwd, ["src"]);
    await new Folder(workspace?.work ?? "").mkdir("src");
    await new Folder(workspace?.work ?? "").writeText("src/new.txt", "scaffolded");
    await workspace?.moveInto();

    await workspace?.restoreInto();

    expect(await new Folder(cwd).readIfExists("src/old.txt")).toBe("original");
    expect(await new Folder(cwd).list("src")).toEqual(["old.txt"]);
  });

  it("never replaces a .git the project holds", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, {});
    await new Folder(cwd).mkdir(".git");
    await new Folder(cwd).writeText(".git/HEAD", "mine");
    const workspace = await ScaffoldWorkspace.open(cwd, [".git"]);
    await new Folder(workspace?.work ?? "").mkdir(".git");
    await new Folder(workspace?.work ?? "").writeText(".git/HEAD", "theirs");

    await workspace?.moveInto();

    expect(await new Folder(cwd).readIfExists(".git/HEAD")).toBe("mine");
    expect(await workspace?.replaced()).toEqual([]);
  });

  it("fails when the scaffold removed the directory it ran in", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, { "a.txt": "x" });
    const workspace = await ScaffoldWorkspace.open(cwd, ["a.txt"]);
    await new Folder(dirname(workspace?.work ?? "")).remove(basename(workspace?.work ?? ""), {
      recursive: true,
    });

    expect(
      await rejectionOf(() => {
        return workspace?.moveInto();
      }),
    ).toMatchObject({ code: "E_NOT_FOUND" });
  });

  it.skipIf(process.platform === "win32")("keeps the backup to its owner", async ({ dir }) => {
    const cwd = await aProjectHolding(dir, { "a.txt": "x" });
    const workspace = await ScaffoldWorkspace.open(cwd, ["a.txt"]);
    await new Folder(workspace?.work ?? "").writeText("a.txt", "y");
    await workspace?.moveInto();

    const [entry] = ((await new Folder(dir).list(".")) ?? []).filter((name) => {
      return name !== "app";
    });

    expect((await new Folder(dir).stat(join(entry ?? "", "backup")))?.mode).toBe(0o700);
  });

  it.skipIf(process.platform === "win32")(
    "moves the scaffold into a project folder that is a link out of its parent",
    async ({ dir }) => {
      const real = await aProjectHolding(join(dir, "ext"), { "a.txt": "x" });
      await mkdir(join(dir, "work"));
      const cwd = join(dir, "work", "app");
      await symlink(real, cwd);
      const workspace = await ScaffoldWorkspace.open(cwd, ["a.txt"]);
      await new Folder(workspace?.work ?? "").writeText("new.txt", "new");

      await workspace?.moveInto();
      await workspace?.drop();

      expect(await new Folder(real).readIfExists("new.txt")).toBe("new");
      expect(await readdir(join(dir, "work"))).toEqual(["app"]);
    },
  );

  it("backs up an entry that differs from the scaffold's only in case, when the volume ignores case", async ({
    dir,
  }) => {
    const cwd = await aProjectHolding(dir, { "readme.md": "mine" });
    const caseless = (await new Folder(cwd).stat("README.md")) !== undefined;
    const workspace = await ScaffoldWorkspace.open(cwd, ["readme.md"]);
    await new Folder(workspace?.work ?? "").writeText("README.md", "theirs");

    await workspace?.moveInto();

    expect(await new Folder(cwd).readIfExists("README.md")).toBe("theirs");
    expect(await workspace?.replaced()).toEqual(caseless ? ["readme.md"] : []);
  });
});
