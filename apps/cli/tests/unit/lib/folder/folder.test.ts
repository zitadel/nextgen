import { chmod, mkdir, readdir, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { FsSafeError } from "@openclaw/fs-safe";
import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";

import { rejectionOf } from "@tests/helpers/thrown-value";

import { Folder } from "@/lib/folder";
import { entryExists, pathExists, readIfExists } from "@/lib/fs";

describe("Folder", () => {
  it("reads a file inside its folder", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "hello");

    expect(await new Folder(dir).readIfExists("a.txt")).toBe("hello");
  });

  it("reads undefined for a missing file", async ({ dir }) => {
    expect(await new Folder(dir).readIfExists("missing.txt")).toBeUndefined();
  });

  it("writes a file, creating the folders above it", async ({ dir }) => {
    await new Folder(dir).writeText("a/b/c.txt", "deep");

    expect(await readIfExists(join(dir, "a", "b", "c.txt"))).toBe("deep");
  });

  it("refuses a path that leaves its folder", async ({ dir }) => {
    const folder = join(dir, "project");
    await mkdir(folder);

    const error = await rejectionOf(() => {
      return new Folder(folder).writeText("../escape.txt", "x");
    });

    expect(error).toBeInstanceOf(FsSafeError);
    expect(await pathExists(join(dir, "escape.txt"))).toBe(false);
  });

  it.skipIf(process.platform === "win32")(
    "refuses to write through a link that points outside its folder",
    async ({ dir }) => {
      const folder = join(dir, "project");
      const outside = join(dir, "outside");
      await mkdir(folder);
      await mkdir(outside);
      await symlink(outside, join(folder, "link"));

      const error = await rejectionOf(() => {
        return new Folder(folder).writeText("link/x.txt", "pwned");
      });

      expect(error).toMatchObject({ message: "symlink not allowed" });
      expect(await pathExists(join(outside, "x.txt"))).toBe(false);
    },
  );

  it.skipIf(process.platform === "win32")(
    "removes a link itself and leaves the files behind it in place",
    async ({ dir }) => {
      const folder = join(dir, "project");
      const outside = join(dir, "outside");
      await mkdir(folder);
      await mkdir(outside);
      await writeFile(join(outside, "keep.txt"), "precious");
      await symlink(outside, join(folder, "link"));

      await new Folder(folder).remove("link", { recursive: true, force: true });

      expect(await readIfExists(join(outside, "keep.txt"))).toBe("precious");
      expect(await entryExists(join(folder, "link"))).toBe(false);
    },
  );

  it("lists an empty result for a missing folder", async ({ dir }) => {
    expect(await new Folder(dir).listIfExists("missing")).toEqual([]);
  });

  it("refuses to create a folder where a file already is", async ({ dir }) => {
    await writeFile(join(dir, "f"), "x");

    const error = await rejectionOf(() => {
      return new Folder(dir).mkdir("f");
    });

    expect(error).toMatchObject({ message: "f exists and is not a folder" });
  });

  it("describes a file, a folder and a missing path", async ({ dir }) => {
    await writeFile(join(dir, "f"), "x");
    await mkdir(join(dir, "d"));

    const folder = new Folder(dir);

    expect(await folder.stat("f")).toMatchObject({ isFile: true, isDirectory: false });
    expect(await folder.stat("d")).toMatchObject({ isFile: false, isDirectory: true });
    expect(await folder.stat("missing")).toBeUndefined();
  });

  it.skipIf(process.platform === "win32")("refuses to describe a link", async ({ dir }) => {
    await writeFile(join(dir, "secret.txt"), "x");
    await symlink(join(dir, "secret.txt"), join(dir, "link"));

    const error = await rejectionOf(() => {
      return new Folder(dir).stat("link");
    });

    expect(error).toMatchObject({ message: "symlink not allowed" });
  });

  it.skipIf(process.platform === "win32")(
    "sets the mode of a file inside the folder",
    async ({ dir }) => {
      await writeFile(join(dir, "a.txt"), "x");

      await new Folder(dir).chmod("a.txt", 0o600);

      expect(await new Folder(dir).stat("a.txt")).toMatchObject({ mode: 0o600 });
    },
  );

  it.skipIf(process.platform === "win32")(
    "refuses to set the mode through a link",
    async ({ dir }) => {
      await writeFile(join(dir, "secret.txt"), "x");
      await chmod(join(dir, "secret.txt"), 0o644);
      await symlink(join(dir, "secret.txt"), join(dir, "link"));

      const error = await rejectionOf(() => {
        return new Folder(dir).chmod("link", 0o600);
      });

      expect(error).toMatchObject({ message: "symlink not allowed" });
      expect(await new Folder(dir).stat("secret.txt")).toMatchObject({ mode: 0o644 });
    },
  );

  it("replaces a file's contents and leaves no temporary file behind", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "old");

    await new Folder(dir).replaceText("a.txt", "new");

    expect(await readIfExists(join(dir, "a.txt"))).toBe("new");
    expect(await readdir(dir)).toEqual(["a.txt"]);
  });

  it.skipIf(process.platform === "win32")(
    "refuses a link at the target, and leaves it and what it points at untouched",
    async ({ dir }) => {
      await writeFile(join(dir, "secret.txt"), "original");
      await symlink(join(dir, "secret.txt"), join(dir, "a.txt"));

      const error = await rejectionOf(() => {
        return new Folder(dir).replaceText("a.txt", "new");
      });

      expect(error).toMatchObject({ message: "symlink not allowed" });
      expect(await readIfExists(join(dir, "secret.txt"))).toBe("original");
    },
  );

  it.skipIf(process.platform === "win32")(
    "refuses to create a folder through a dangling link, and creates nothing",
    async ({ dir }) => {
      await symlink(join(dir, "missing"), join(dir, "dangling"));

      const error = await rejectionOf(() => {
        return new Folder(dir).mkdir("dangling");
      });

      expect(error).toMatchObject({ message: "symlink not allowed" });
      expect(await readdir(dir)).toEqual(["dangling"]);
    },
  );

  it("keeps the mode of a file it replaces when no mode is given", async ({ dir }) => {
    await writeFile(join(dir, "a.sh"), "old");
    await chmod(join(dir, "a.sh"), 0o755);

    await new Folder(dir).replaceText("a.sh", "new");

    expect(await new Folder(dir).stat("a.sh")).toMatchObject({ mode: 0o755 });
  });

  it("gives a new file the default mode, as a plain write does", async ({ dir }) => {
    await new Folder(dir).writeText("new.txt", "x");

    expect(await new Folder(dir).stat("new.txt")).toMatchObject({
      mode: 0o666 & ~process.umask(),
    });
  });

  it.skipIf(process.platform === "win32")(
    "refuses to copy a tree into a folder that is a link",
    async ({ dir }) => {
      const bundle = join(dir, "bundle");
      await mkdir(join(bundle, "skill"), { recursive: true });
      await writeFile(join(bundle, "skill", "a.txt"), "x");
      await mkdir(join(dir, "real"));
      await symlink(join(dir, "real"), join(dir, "linked"));

      const error = await rejectionOf(() => {
        return new Folder(dir).copyTreeFrom(new Folder(bundle), "skill", "linked/skill");
      });

      expect(error).toBeInstanceOf(Error);
      expect(await readdir(join(dir, "real"))).toEqual([]);
    },
  );

  it("leaves a folder that already exists alone when asked for it as private", async ({ dir }) => {
    await mkdir(join(dir, "existing"), { mode: 0o755 });

    await new Folder(dir).mkdir("existing", { private: true });

    expect(await pathExists(join(dir, "existing"))).toBe(true);
  });

  it("copies a nested folder tree into a nested target path", async ({ dir }) => {
    const bundle = join(dir, "bundle");
    const project = join(dir, "project");
    await mkdir(join(bundle, "skill", "sub"), { recursive: true });
    await writeFile(join(bundle, "skill", "sub", "a.txt"), "copied");
    await mkdir(project);

    await new Folder(project).copyTreeFrom(new Folder(bundle), "skill", "agents/skill");

    expect(await readIfExists(join(project, "agents", "skill", "sub", "a.txt"))).toBe("copied");
  });

  it.skipIf(process.platform === "win32")(
    "refuses a link inside the source folder and copies nothing",
    async ({ dir }) => {
      const bundle = join(dir, "bundle");
      const project = join(dir, "project");
      await mkdir(join(bundle, "skill"), { recursive: true });
      await writeFile(join(dir, "secret.txt"), "secret");
      await symlink(join(dir, "secret.txt"), join(bundle, "skill", "leak.txt"));
      await mkdir(project);

      const error = await rejectionOf(() => {
        return new Folder(project).copyTreeFrom(new Folder(bundle), "skill", "skill");
      });

      expect(error).toBeInstanceOf(Error);
      expect(error).toMatchObject({ message: expect.stringContaining("link") });
      expect(await entryExists(join(project, "skill", "leak.txt"))).toBe(false);
    },
  );

  it.skipIf(process.platform === "win32")(
    "refuses a folder that is itself a link",
    async ({ dir }) => {
      const outside = join(dir, "outside");
      await mkdir(outside);
      await symlink(outside, join(dir, "linked"));

      const error = await rejectionOf(() => {
        return new Folder(join(dir, "linked")).writeText("x.txt", "pwned");
      });

      expect(error).toMatchObject({ message: "symlink not allowed" });
      expect(await readdir(outside)).toEqual([]);
    },
  );

  it.skipIf(process.platform === "win32")(
    "refuses to replace a link at the target even when a mode is given",
    async ({ dir }) => {
      await writeFile(join(dir, "secret.txt"), "original");
      await symlink(join(dir, "secret.txt"), join(dir, "a.txt"));

      const error = await rejectionOf(() => {
        return new Folder(dir).replaceText("a.txt", "new", { mode: 0o600 });
      });

      expect(error).toMatchObject({ message: "symlink not allowed" });
      expect(await readIfExists(join(dir, "secret.txt"))).toBe("original");
    },
  );

  it.skipIf(process.platform === "win32")(
    "leaves an installed folder as it was when the bundle holds a link",
    async ({ dir }) => {
      const bundle = join(dir, "bundle");
      const project = join(dir, "project");
      await mkdir(join(bundle, "skill"), { recursive: true });
      await symlink(join(dir, "elsewhere"), join(bundle, "skill", "leak.txt"));
      await mkdir(join(project, "skill"), { recursive: true });
      await writeFile(join(project, "skill", "installed.txt"), "installed");

      await expect(
        new Folder(project).copyTreeFrom(new Folder(bundle), "skill", "skill"),
      ).rejects.toThrow("link");

      expect(await readIfExists(join(project, "skill", "installed.txt"))).toBe("installed");
    },
  );

  it("leaves no temporary file behind when the replacement fails", async ({ dir }) => {
    await mkdir(join(dir, "folder"));
    await writeFile(join(dir, "folder", "inner.txt"), "x");

    await expect(new Folder(dir).replaceText("folder", "new")).rejects.toThrow();

    expect(await readdir(dir)).toEqual(["folder"]);
  });
});
