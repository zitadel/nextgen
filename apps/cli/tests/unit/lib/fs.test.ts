import { chmod, mkdir, readdir, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { FsSafeError } from "@openclaw/fs-safe";
import { describe, expect } from "vitest";

import { rejectionOf } from "@tests/helpers/thrown-value";

import {
  Fs,
  entryExists,
  isFile,
  pathExists,
  pathExistsStrict,
  readDirIfExists,
  readIfExists,
  readIfReadable,
} from "@/lib/fs";
import { it } from "@tests/fixtures";

describe("pathExists", () => {
  it("is true for a file and a directory, false for a missing path", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "x");

    expect(await pathExists(join(dir, "a.txt"))).toBe(true);
    expect(await pathExists(dir)).toBe(true);
    expect(await pathExists(join(dir, "missing"))).toBe(false);
  });

  it("is false when the parent is a file rather than a directory", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "x");

    expect(await pathExists(join(dir, "a.txt", "child"))).toBe(false);
  });
});

describe("readIfExists", () => {
  it("returns the text of an existing file", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "hello");

    expect(await readIfExists(join(dir, "a.txt"))).toBe("hello");
  });

  it("returns undefined for a missing file", async ({ dir }) => {
    expect(await readIfExists(join(dir, "missing"))).toBeUndefined();
  });

  it("throws for a path that exists but cannot be read as a file", async ({ dir }) => {
    await mkdir(join(dir, "folder"));

    await expect(readIfExists(join(dir, "folder"))).rejects.toMatchObject({ code: "EISDIR" });
  });

  it.skipIf(process.getuid?.() === 0 || process.platform === "win32")(
    "throws for a file the user may not read",
    async ({ dir }) => {
      const file = join(dir, "secret");
      await writeFile(file, "x");
      await chmod(file, 0o000);

      await expect(readIfExists(file)).rejects.toMatchObject({ code: "EACCES" });
    },
  );
});

describe("pathExistsStrict", () => {
  it("is true for an existing path and false for a missing one", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "x");

    expect(await pathExistsStrict(join(dir, "a.txt"))).toBe(true);
    expect(await pathExistsStrict(join(dir, "missing"))).toBe(false);
  });

  it("throws when the parent is a file rather than a directory", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "x");

    await expect(pathExistsStrict(join(dir, "a.txt", "child"))).rejects.toMatchObject({
      code: "ENOTDIR",
    });
  });
});

describe("readIfReadable", () => {
  it("returns the text of a readable file", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "hello");

    expect(await readIfReadable(join(dir, "a.txt"))).toBe("hello");
  });

  it("returns undefined for a missing file and for one that cannot be read", async ({ dir }) => {
    await mkdir(join(dir, "folder"));

    expect(await readIfReadable(join(dir, "missing"))).toBeUndefined();
    expect(await readIfReadable(join(dir, "folder"))).toBeUndefined();
  });
});

describe("readDirIfExists", () => {
  it("lists the entries of an existing directory", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "x");

    expect(await readDirIfExists(dir)).toEqual(["a.txt"]);
  });

  it("returns an empty list for a missing directory", async ({ dir }) => {
    expect(await readDirIfExists(join(dir, "missing"))).toEqual([]);
  });

  it("rethrows when the path is a file rather than a directory", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "x");

    await expect(readDirIfExists(join(dir, "a.txt"))).rejects.toMatchObject({ code: "ENOTDIR" });
  });
});

describe("isFile", () => {
  it("is true for a regular file", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "x");

    expect(await isFile(join(dir, "a.txt"))).toBe(true);
  });

  it("is false for a directory", async ({ dir }) => {
    expect(await isFile(dir)).toBe(false);
  });

  it("is false for a path that does not exist", async ({ dir }) => {
    expect(await isFile(join(dir, "missing"))).toBe(false);
  });
});

describe("entryExists", () => {
  it("counts a link whose target is missing as an entry", async ({ dir }) => {
    await symlink(join(dir, "missing"), join(dir, "dangling"));

    expect(await entryExists(join(dir, "dangling"))).toBe(true);
    expect(await pathExists(join(dir, "dangling"))).toBe(false);
  });

  it("is false for a missing path and true for a file", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "x");

    expect(await entryExists(join(dir, "a.txt"))).toBe(true);
    expect(await entryExists(join(dir, "missing"))).toBe(false);
  });
});

describe("Fs", () => {
  it("reads a file inside its folder", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "hello");

    expect(await new Fs(dir).readIfExists("a.txt")).toBe("hello");
  });

  it("reads undefined for a missing file", async ({ dir }) => {
    expect(await new Fs(dir).readIfExists("missing.txt")).toBeUndefined();
  });

  it("writes a file, creating the folders above it", async ({ dir }) => {
    await new Fs(dir).writeText("a/b/c.txt", "deep");

    expect(await readIfExists(join(dir, "a", "b", "c.txt"))).toBe("deep");
  });

  it("refuses a path that leaves its folder", async ({ dir }) => {
    const folder = join(dir, "project");
    await mkdir(folder);

    const error = await rejectionOf(() => {
      return new Fs(folder).writeText("../escape.txt", "x");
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
        return new Fs(folder).writeText("link/x.txt", "pwned");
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

      await new Fs(folder).remove("link", { recursive: true, force: true });

      expect(await readIfExists(join(outside, "keep.txt"))).toBe("precious");
      expect(await entryExists(join(folder, "link"))).toBe(false);
    },
  );

  it("refuses to create a file that already exists", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "original");

    const error = await rejectionOf(() => {
      return new Fs(dir).createText("a.txt", "replacement");
    });

    expect(error).toBeInstanceOf(FsSafeError);
    expect(error).toMatchObject({ code: "already-exists" });
    expect(await readIfExists(join(dir, "a.txt"))).toBe("original");
  });

  it("lists an empty result for a missing folder", async ({ dir }) => {
    expect(await new Fs(dir).listIfExists("missing")).toEqual([]);
  });

  it("refuses to create a folder where a file already is", async ({ dir }) => {
    await writeFile(join(dir, "f"), "x");

    const error = await rejectionOf(() => {
      return new Fs(dir).mkdir("f");
    });

    expect(error).toMatchObject({ message: "f exists and is not a folder" });
  });

  it("describes a file, a folder and a missing path", async ({ dir }) => {
    await writeFile(join(dir, "f"), "x");
    await mkdir(join(dir, "d"));

    const folder = new Fs(dir);

    expect(await folder.stat("f")).toMatchObject({ isFile: true, isDirectory: false });
    expect(await folder.stat("d")).toMatchObject({ isFile: false, isDirectory: true });
    expect(await folder.stat("missing")).toBeUndefined();
  });

  it.skipIf(process.platform === "win32")("refuses to describe a link", async ({ dir }) => {
    await writeFile(join(dir, "secret.txt"), "x");
    await symlink(join(dir, "secret.txt"), join(dir, "link"));

    const error = await rejectionOf(() => {
      return new Fs(dir).stat("link");
    });

    expect(error).toMatchObject({ message: "symlink not allowed" });
  });

  it.skipIf(process.platform === "win32")(
    "sets the mode of a file inside the folder",
    async ({ dir }) => {
      await writeFile(join(dir, "a.txt"), "x");

      await new Fs(dir).chmod("a.txt", 0o600);

      expect(await new Fs(dir).stat("a.txt")).toMatchObject({ mode: 0o600 });
    },
  );

  it.skipIf(process.platform === "win32")(
    "refuses to set the mode through a link",
    async ({ dir }) => {
      await writeFile(join(dir, "secret.txt"), "x");
      await chmod(join(dir, "secret.txt"), 0o644);
      await symlink(join(dir, "secret.txt"), join(dir, "link"));

      const error = await rejectionOf(() => {
        return new Fs(dir).chmod("link", 0o600);
      });

      expect(error).toMatchObject({ message: "symlink not allowed" });
      expect(await new Fs(dir).stat("secret.txt")).toMatchObject({ mode: 0o644 });
    },
  );

  it("replaces a file's contents and leaves no temporary file behind", async ({ dir }) => {
    await writeFile(join(dir, "a.txt"), "old");

    await new Fs(dir).replaceText("a.txt", "new");

    expect(await readIfExists(join(dir, "a.txt"))).toBe("new");
    expect(await readdir(dir)).toEqual(["a.txt"]);
  });

  it.skipIf(process.platform === "win32")(
    "refuses a link at the target, and leaves it and what it points at untouched",
    async ({ dir }) => {
      await writeFile(join(dir, "secret.txt"), "original");
      await symlink(join(dir, "secret.txt"), join(dir, "a.txt"));

      const error = await rejectionOf(() => {
        return new Fs(dir).replaceText("a.txt", "new");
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
        return new Fs(dir).mkdir("dangling");
      });

      expect(error).toMatchObject({ message: "symlink not allowed" });
      expect(await readdir(dir)).toEqual(["dangling"]);
    },
  );

  it("keeps the mode of a file it replaces when no mode is given", async ({ dir }) => {
    await writeFile(join(dir, "a.sh"), "old");
    await chmod(join(dir, "a.sh"), 0o755);

    await new Fs(dir).replaceText("a.sh", "new");

    expect(await new Fs(dir).stat("a.sh")).toMatchObject({ mode: 0o755 });
  });

  it("gives a new file the default mode, as a plain write does", async ({ dir }) => {
    await new Fs(dir).writeText("new.txt", "x");

    expect(await new Fs(dir).stat("new.txt")).toMatchObject({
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
        return new Fs(dir).copyTreeFrom(new Fs(bundle), "skill", "linked/skill");
      });

      expect(error).toBeInstanceOf(Error);
      expect(await readdir(join(dir, "real"))).toEqual([]);
    },
  );

  it("leaves a folder that already exists alone when asked for it as private", async ({ dir }) => {
    await mkdir(join(dir, "existing"), { mode: 0o755 });

    await new Fs(dir).mkdir("existing", { private: true });

    expect(await pathExists(join(dir, "existing"))).toBe(true);
  });

  it("copies a nested folder tree into a nested target path", async ({ dir }) => {
    const bundle = join(dir, "bundle");
    const project = join(dir, "project");
    await mkdir(join(bundle, "skill", "sub"), { recursive: true });
    await writeFile(join(bundle, "skill", "sub", "a.txt"), "copied");
    await mkdir(project);

    await new Fs(project).copyTreeFrom(new Fs(bundle), "skill", "agents/skill");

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
        return new Fs(project).copyTreeFrom(new Fs(bundle), "skill", "skill");
      });

      expect(error).toBeInstanceOf(Error);
      expect(error).toMatchObject({ message: expect.stringContaining("link") });
      expect(await entryExists(join(project, "skill", "leak.txt"))).toBe(false);
    },
  );
});
