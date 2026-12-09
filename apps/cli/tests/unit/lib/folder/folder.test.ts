import { existsSync, statSync } from "node:fs";
import {
  chmod,
  link,
  lstat,
  mkdir,
  readdir,
  readFile,
  realpath,
  stat,
  symlink,
  writeFile,
} from "node:fs/promises";
import { tmpdir } from "node:os";
import { randomUUID } from "node:crypto";
import { join, parse, relative } from "node:path";

import { execa } from "execa";

import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";
import { removeTree } from "@tests/fixtures/scratch";

import { rejectionOf } from "@tests/helpers/thrown-value";

import { Folder, type FolderEntry } from "@/lib/folder";

/** A folder on another filesystem than the temporary folder, where one exists (Linux). */
const SHARED_MEMORY = "/dev/shm";

/** Whether {@link SHARED_MEMORY} lies on another filesystem, so a rename to it gives EXDEV. */
const ACROSS_DEVICES =
  existsSync(SHARED_MEMORY) && statSync(SHARED_MEMORY).dev !== statSync(tmpdir()).dev;

/** The test, with a fresh folder on {@link SHARED_MEMORY} that is removed when the test ends. */
const acrossDevices = it.extend<{ away: string }>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest requires a destructured first argument.
  async away({}, use) {
    const away = join(SHARED_MEMORY, `folder-${randomUUID()}`);
    await mkdir(away);
    await use(away);
    await removeTree(away);
  },
});

describe("Folder", () => {
  describe("readIfExists", () => {
    it("reads a file inside its folder", async ({ dir }) => {
      await writeFile(join(dir, "a.txt"), "hello");

      const text = await new Folder(dir).readIfExists("a.txt");

      expect(text).toBe("hello");
    });

    it("answers undefined for a missing file", async ({ dir }) => {
      const text = await new Folder(dir).readIfExists("missing.txt");

      expect(text).toBeUndefined();
    });

    it.skipIf(process.platform === "win32")(
      "reads through a link that stays inside the folder",
      async ({ dir }) => {
        await writeFile(join(dir, ".env"), "A=1");
        await symlink(".env", join(dir, ".env.local"));

        const text = await new Folder(dir).readIfExists(".env.local");

        expect(text).toBe("A=1");
      },
    );

    it.skipIf(process.platform === "win32")(
      "reads through a linked folder that stays inside the folder",
      async ({ dir }) => {
        await mkdir(join(dir, "real"));
        await writeFile(join(dir, "real", "a.txt"), "x");
        await symlink("real", join(dir, "linked"));

        const text = await new Folder(dir).readIfExists("linked/a.txt");

        expect(text).toBe("x");
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses to read through a link that points outside the folder",
      async ({ dir, other }) => {
        await writeFile(join(other, "secret.txt"), "secret");
        await symlink(join(other, "secret.txt"), join(dir, "link"));

        const error = await rejectionOf(() => {
          return new Folder(dir).readIfExists("link");
        });

        expect(error).toBeInstanceOf(Error);

        expect(error).toMatchObject({ code: "ELINK" });
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses to read a named pipe, which nothing may ever finish writing",
      async ({ dir }) => {
        await execa("mkfifo", [join(dir, "state.json")]);

        const error = await rejectionOf(() => {
          return new Folder(dir).readIfExists("state.json");
        });

        expect(error).toBeInstanceOf(Error);

        expect(error).toMatchObject({ code: "ENOTFILE" });
      },
    );
  });

  describe("readIfExists with links that point nowhere", () => {
    it.skipIf(process.platform === "win32")(
      "refuses a link that names itself through a missing folder instead of waiting forever",
      async ({ dir }) => {
        await symlink("x/../a", join(dir, "a"));

        const error = await rejectionOf(() => {
          return new Folder(dir).readIfExists("a");
        });

        expect(error).toMatchObject({ code: "ELOOP" });
      },
    );

    it.skipIf(process.platform === "win32")(
      "names the path of a link loop instead of the kernel's ELOOP",
      async ({ dir }) => {
        await symlink("a", join(dir, "a"));

        const error = await rejectionOf(() => {
          return new Folder(dir).readIfExists("a");
        });

        expect(error).toMatchObject({ message: expect.stringContaining("go round in a loop") });
      },
    );

    it.skipIf(process.platform === "win32")(
      "names the path of a link loop the user's own file leads through",
      async ({ dir }) => {
        await symlink("a", join(dir, "a"));

        const error = await rejectionOf(() => {
          return Folder.file(join(dir, "a")).readIfExists();
        });

        expect(error).toMatchObject({ message: expect.stringContaining("go round in a loop") });
      },
    );

    it.skipIf(process.platform === "win32")(
      "answers undefined for the stat of a link that names itself through a missing folder",
      async ({ dir }) => {
        await symlink("x/../a", join(dir, "a"));

        expect(await new Folder(dir).stat("a")).toBeUndefined();
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses to read a credential through a link that stays inside the folder",
      async ({ dir }) => {
        await mkdir(join(dir, ".zitadel"));
        await writeFile(join(dir, "tracked.json"), "{}");
        await symlink("../tracked.json", join(dir, ".zitadel", "secret"));

        const error = await rejectionOf(() => {
          return new Folder(dir).readIfExists(".zitadel/secret", { credential: true });
        });

        expect(error).toMatchObject({ code: "ELINK" });
      },
    );
  });

  describe("readIfReadable", () => {
    it("reads a file inside its folder", async ({ dir }) => {
      await writeFile(join(dir, "a.txt"), "hello");

      expect(await new Folder(dir).readIfReadable("a.txt")).toBe("hello");
    });

    it("answers undefined for a path that leaves the folder", async ({ dir }) => {
      expect(await new Folder(dir).readIfReadable("../a.txt")).toBeUndefined();
    });

    it("answers undefined for a link out of the folder", async ({ dir, other }) => {
      await writeFile(join(other, "a.txt"), "outside");
      await symlink(join(other, "a.txt"), join(dir, "a.txt"));

      expect(await new Folder(dir).readIfReadable("a.txt")).toBeUndefined();
    });

    it.skipIf(process.platform === "win32")(
      "answers undefined for a named pipe without reading it",
      async ({ dir }) => {
        await execa("mkfifo", [join(dir, "pipe")]);

        expect(await new Folder(dir).readIfReadable("pipe")).toBeUndefined();
      },
    );
  });

  describe("readBytesIfExists", () => {
    it("reads bytes that are not UTF-8 unchanged", async ({ dir }) => {
      await writeFile(join(dir, ".env"), Buffer.from([0x41, 0x3d, 0xe9, 0x0a]));

      const bytes = await new Folder(dir).readBytesIfExists(".env");

      expect(bytes).toEqual(Buffer.from([0x41, 0x3d, 0xe9, 0x0a]));
    });

    it("answers undefined for a missing file", async ({ dir }) => {
      expect(await new Folder(dir).readBytesIfExists("missing")).toBeUndefined();
    });
  });

  describe("writeText", () => {
    it("writes bytes that are not UTF-8 unchanged", async ({ dir }) => {
      await new Folder(dir).writeText(".env", Buffer.from([0x41, 0x3d, 0xe9, 0x0a]));

      expect(await readFile(join(dir, ".env"))).toEqual(Buffer.from([0x41, 0x3d, 0xe9, 0x0a]));
    });

    it("writes a file, creating the folders above it", async ({ dir }) => {
      await new Folder(dir).writeText("a/b/c.txt", "deep");

      const text = await new Folder(dir).readIfExists("a/b/c.txt");

      expect(text).toBe("deep");
    });

    it("replaces a file that is already there", async ({ dir }) => {
      await writeFile(join(dir, "a.txt"), "old");

      await new Folder(dir).writeText("a.txt", "new");

      const text = await new Folder(dir).readIfExists("a.txt");

      expect(text).toBe("new");
    });

    it("leaves no temporary file behind after a write", async ({ dir }) => {
      await new Folder(dir).writeText("a.txt", "x");

      const names = await readdir(dir);

      expect(names).toEqual(["a.txt"]);
    });

    it("refuses to replace a file when exclusive is set", async ({ dir }) => {
      await writeFile(join(dir, "a.txt"), "old");

      const error = await rejectionOf(() => {
        return new Folder(dir).writeText("a.txt", "new", { exclusive: true });
      });

      expect(error).toBeInstanceOf(Error);

      expect(error).toMatchObject({ code: "EEXIST" });
      expect(await new Folder(dir).readIfExists("a.txt")).toBe("old");
    });

    it("writes a new file when exclusive is set and nothing is there", async ({ dir }) => {
      await new Folder(dir).writeText("a.txt", "new", { exclusive: true });

      expect(await new Folder(dir).readIfExists("a.txt")).toBe("new");
    });

    it("keeps the mode of a file it replaces when no mode is given", async ({ dir }) => {
      await writeFile(join(dir, "a.sh"), "old");
      await chmod(join(dir, "a.sh"), 0o755);

      await new Folder(dir).writeText("a.sh", "new");

      expect((await new Folder(dir).stat("a.sh"))?.mode).toBe(0o755);
    });

    it("gives a file the mode it is asked for", async ({ dir }) => {
      await new Folder(dir).writeText("a.txt", "x", { mode: 0o600 });

      expect((await new Folder(dir).stat("a.txt"))?.mode).toBe(0o600);
    });

    it("gives a new file the default mode for the umask", async ({ dir }) => {
      await new Folder(dir).writeText("new.txt", "x");

      expect((await new Folder(dir).stat("new.txt"))?.mode).toBe(0o666 & ~process.umask());
    });

    it("refuses a path that leaves its folder", async ({ dir }) => {
      const folder = join(dir, "project");
      await mkdir(folder);

      const error = await rejectionOf(() => {
        return new Folder(folder).writeText("../escape.txt", "x");
      });

      expect(error).toBeInstanceOf(Error);

      expect(error).toMatchObject({ code: "EOUTSIDE" });
      expect(await new Folder(dir).stat("escape.txt")).toBeUndefined();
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

        expect(error).toBeInstanceOf(Error);

        expect(error).toMatchObject({ code: "ELINK" });
        expect(await new Folder(outside).stat("x.txt")).toBeUndefined();
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses a link at the target that points outside, and leaves what it points at untouched",
      async ({ dir, other }) => {
        await writeFile(join(other, "secret.txt"), "original");
        await symlink(join(other, "secret.txt"), join(dir, "a.txt"));

        const error = await rejectionOf(() => {
          return new Folder(dir).writeText("a.txt", "new");
        });

        expect(error).toBeInstanceOf(Error);

        expect(error).toMatchObject({ code: "ELINK" });
        expect(await readFile(join(other, "secret.txt"), "utf8")).toBe("original");
      },
    );

    it.skipIf(process.platform === "win32")(
      "writes through a link that stays inside the folder",
      async ({ dir }) => {
        await writeFile(join(dir, "CLAUDE.md"), "old");
        await symlink("CLAUDE.md", join(dir, "AGENTS.md"));

        await new Folder(dir).writeText("AGENTS.md", "new");

        expect(await readFile(join(dir, "CLAUDE.md"), "utf8")).toBe("new");
      },
    );

    it.skipIf(process.platform === "win32")(
      "keeps a link that stays inside the folder when it writes through it",
      async ({ dir }) => {
        await writeFile(join(dir, "CLAUDE.md"), "old");
        await symlink("CLAUDE.md", join(dir, "AGENTS.md"));

        await new Folder(dir).writeText("AGENTS.md", "new");

        expect((await lstat(join(dir, "AGENTS.md"))).isSymbolicLink()).toBe(true);
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses to write a credential through a link that stays inside the folder",
      async ({ dir }) => {
        await writeFile(join(dir, "README.md"), "readme");
        await symlink("README.md", join(dir, ".env.local"));

        const error = await rejectionOf(() => {
          return new Folder(dir).writeText(".env.local", "SECRET=s3cret\n", { credential: true });
        });

        expect(error).toBeInstanceOf(Error);

        expect(error).toMatchObject({ code: "ELINK" });
        expect(await readFile(join(dir, "README.md"), "utf8")).toBe("readme");
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses to write a credential into a folder that is a link inside the folder",
      async ({ dir }) => {
        await mkdir(join(dir, "public"));
        await symlink("public", join(dir, ".zitadel"));

        const error = await rejectionOf(() => {
          return new Folder(dir).writeText(".zitadel/secret", "s3cret", { credential: true });
        });

        expect(error).toBeInstanceOf(Error);

        expect(error).toMatchObject({ code: "ELINK" });
        expect(await new Folder(dir).stat("public/secret")).toBeUndefined();
      },
    );

    it.skipIf(process.platform === "win32")(
      "writes into a folder that is itself reached through a link",
      async ({ dir, other }) => {
        await symlink(other, join(dir, "linked"));

        await new Folder(join(dir, "linked")).writeText("x.txt", "written");

        expect(await readFile(join(other, "x.txt"), "utf8")).toBe("written");
      },
    );

    it.skipIf(process.platform === "win32")(
      "replaces a file with a hard link elsewhere, so the other name keeps what it held",
      async ({ dir, other }) => {
        await writeFile(join(dir, "a.txt"), "old");
        await link(join(dir, "a.txt"), join(other, "a.txt"));

        await new Folder(dir).writeText("a.txt", "new");

        expect(await readFile(join(other, "a.txt"), "utf8")).toBe("old");
      },
    );

    it.skipIf(process.platform === "win32")(
      "keeps the mode of a file with a hard link elsewhere when it replaces it",
      async ({ dir, other }) => {
        await writeFile(join(dir, "a.txt"), "old");
        await chmod(join(dir, "a.txt"), 0o666);
        await link(join(dir, "a.txt"), join(other, "a.txt"));

        await new Folder(dir).writeText("a.txt", "new");

        expect((await stat(join(dir, "a.txt"))).mode & 0o777).toBe(0o666);
      },
    );

    it.skipIf(process.platform === "win32" || process.getuid?.() === 0)(
      "refuses to replace a read-only file with a hard link elsewhere",
      async ({ dir, other }) => {
        await writeFile(join(dir, "a.txt"), "old");
        await chmod(join(dir, "a.txt"), 0o444);
        await link(join(dir, "a.txt"), join(other, "a.txt"));

        const error = await rejectionOf(() => {
          return new Folder(dir).writeText("a.txt", "new");
        });

        expect(error).toMatchObject({ code: "EACCES" });
      },
    );

    it.skipIf(process.platform === "win32")(
      "keeps the mode of a file it replaces atomically, wider than the umask allows",
      async ({ dir }) => {
        await writeFile(join(dir, "a.txt"), "old");
        await chmod(join(dir, "a.txt"), 0o664);

        await new Folder(dir).writeText("a.txt", "new", { atomic: true });

        expect((await stat(join(dir, "a.txt"))).mode & 0o777).toBe(0o664);
      },
    );

    it.skipIf(process.platform === "win32")(
      "replaces the file with a new one when atomic is set",
      async ({ dir }) => {
        await writeFile(join(dir, "a.txt"), "old");
        await link(join(dir, "a.txt"), join(dir, "b.txt"));

        await new Folder(dir).writeText("a.txt", "new", { atomic: true });

        expect(await readFile(join(dir, "b.txt"), "utf8")).toBe("old");
      },
    );

    it.skipIf(process.platform === "win32" || process.getuid?.() === 0)(
      "writes a file it may change in a folder it may not",
      async ({ dir }) => {
        await mkdir(join(dir, "locked"));
        await writeFile(join(dir, "locked", "a.txt"), "old");
        await chmod(join(dir, "locked"), 0o555);

        await new Folder(join(dir, "locked")).writeText("a.txt", "new");

        expect(await readFile(join(dir, "locked", "a.txt"), "utf8")).toBe("new");
      },
    );

    it("leaves the mode of a file already there when a mode is given", async ({ dir }) => {
      await writeFile(join(dir, "a.txt"), "old");
      await chmod(join(dir, "a.txt"), 0o644);

      await new Folder(dir).writeText("a.txt", "new", { mode: 0o600 });

      expect((await stat(join(dir, "a.txt"))).mode & 0o777).toBe(0o644);
    });

    it("creates the folder itself when it is missing", async ({ dir }) => {
      await new Folder(join(dir, "new-app")).writeText("a.txt", "x");

      expect(await readFile(join(dir, "new-app", "a.txt"), "utf8")).toBe("x");
    });

    it.skipIf(process.platform === "win32")(
      "creates what a link inside the folder points to when nothing is there yet",
      async ({ dir }) => {
        await symlink("AGENTS.md", join(dir, "CLAUDE.md"));

        await new Folder(dir).writeText("CLAUDE.md", "new");

        expect(await readFile(join(dir, "AGENTS.md"), "utf8")).toBe("new");
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses a link that points nowhere outside the folder",
      async ({ dir, other }) => {
        await symlink(join(other, "missing.txt"), join(dir, "a.txt"));

        const error = await rejectionOf(() => {
          return new Folder(dir).writeText("a.txt", "new");
        });

        expect(error).toBeInstanceOf(Error);
        expect(error).toMatchObject({ code: "ELINK" });
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses a link that points nowhere when exclusive is set",
      async ({ dir }) => {
        await symlink("AGENTS.md", join(dir, "CLAUDE.md"));

        const error = await rejectionOf(() => {
          return new Folder(dir).writeText("CLAUDE.md", "new", { exclusive: true });
        });

        expect(error).toBeInstanceOf(Error);
        expect(error).toMatchObject({ code: "EEXIST" });
      },
    );

    it.skipIf(process.platform === "win32")(
      "writes a private file through a link that stays inside the folder when it is no credential",
      async ({ dir }) => {
        await writeFile(join(dir, "CLAUDE.md"), "old");
        await symlink("CLAUDE.md", join(dir, "AGENTS.md"));

        await new Folder(dir).writeText("AGENTS.md", "new", { mode: 0o600 });

        expect(await readFile(join(dir, "CLAUDE.md"), "utf8")).toBe("new");
      },
    );

    it("leaves no temporary file behind when the write fails", async ({ dir }) => {
      await mkdir(join(dir, "folder"));
      await writeFile(join(dir, "folder", "inner.txt"), "x");

      await rejectionOf(() => {
        return new Folder(dir).writeText("folder", "new");
      });

      expect(await readdir(dir)).toEqual(["folder"]);
    });

    it.skipIf(process.platform === "win32")(
      "refuses a named pipe before it opens it, so the write does not wait for a reader",
      async ({ dir }) => {
        await execa("mkfifo", [join(dir, "pipe")]);

        const error = await rejectionOf(() => {
          return new Folder(dir).writeText("pipe", "x");
        });

        expect(error).toMatchObject({ code: "ENOTFILE" });
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses a named pipe on an atomic write instead of replacing it",
      async ({ dir }) => {
        await execa("mkfifo", [join(dir, "pipe")]);

        const error = await rejectionOf(() => {
          return new Folder(dir).writeText("pipe", "x", { atomic: true });
        });

        expect(error).toMatchObject({ code: "ENOTFILE" });
      },
    );

    it.skipIf(process.platform === "win32")(
      "replaces a credential through a new file, so a hard link to the old one keeps it",
      async ({ dir, other }) => {
        await writeFile(join(dir, "secret"), "old");
        await link(join(dir, "secret"), join(other, "secret"));

        await new Folder(dir).writeText("secret", "new", { credential: true });

        expect(await readFile(join(other, "secret"), "utf8")).toBe("old");
      },
    );

    it.skipIf(process.platform === "win32")(
      "gives a credential mode 0600 even when the file was there with a wider mode",
      async ({ dir }) => {
        await writeFile(join(dir, "secret"), "old", { mode: 0o644 });

        await new Folder(dir).writeText("secret", "new", { credential: true });

        expect((await stat(join(dir, "secret"))).mode & 0o777).toBe(0o600);
      },
    );

    it.skipIf(process.platform === "win32")(
      "writes a file whose name holds a backslash under that name",
      async ({ dir }) => {
        await new Folder(dir).writeText("a\\b.txt", "x");

        expect(await readdir(dir)).toEqual(["a\\b.txt"]);
      },
    );

    it.skipIf(process.platform === "win32")(
      "follows a link to a missing folder named through a link above the project",
      async ({ dir }) => {
        await mkdir(join(dir, "real", "p"), { recursive: true });
        await symlink(join(dir, "real"), join(dir, "alias"));
        await symlink(
          join(dir, "alias", "p", "cfg", "real.env"),
          join(dir, "real", "p", "link.env"),
        );

        await new Folder(join(dir, "real", "p")).writeText("link.env", "A=1");

        expect(await readFile(join(dir, "real", "p", "cfg", "real.env"), "utf8")).toBe("A=1");
      },
    );
  });

  describe("reads through a file", () => {
    it("answers undefined for a path that passes through a file", async ({ dir }) => {
      await writeFile(join(dir, "f"), "x");

      const folder = new Folder(dir);

      expect(await folder.readIfExists("f/x")).toBeUndefined();
      expect(await folder.stat("f/x")).toBeUndefined();
      expect(await folder.list("f/x")).toBeUndefined();
    });

    it("refuses to write through a file", async ({ dir }) => {
      await writeFile(join(dir, "f"), "x");

      const error = await rejectionOf(() => {
        return new Folder(dir).writeText("f/x", "y");
      });

      expect(error).toBeInstanceOf(Error);

      expect(error).toMatchObject({ code: "ENOTDIR" });
    });
  });

  describe("list", () => {
    it("lists the names in a folder", async ({ dir }) => {
      await writeFile(join(dir, "a.txt"), "x");

      const names = await new Folder(dir).list(".");

      expect(names).toEqual(["a.txt"]);
    });

    it("answers undefined for a missing folder", async ({ dir }) => {
      expect(await new Folder(dir).list("missing")).toBeUndefined();
    });

    it("refuses a file where the folder belongs", async ({ dir }) => {
      await writeFile(join(dir, "app"), "x");

      const error = await rejectionOf(() => {
        return new Folder(join(dir, "app")).list(".");
      });

      expect(error).toMatchObject({ code: "ENOTDIR" });
    });
  });

  describe("stat", () => {
    it("describes a file and a folder", async ({ dir }) => {
      await writeFile(join(dir, "f"), "xyz");
      await mkdir(join(dir, "d"));

      const folder = new Folder(dir);

      expect(kindOf(await folder.stat("f"))).toEqual({
        isLink: false,
        isFile: true,
        isDirectory: false,
      });
      expect((await folder.stat("f"))?.size).toBe(3);
      expect(kindOf(await folder.stat("d"))).toEqual({
        isLink: false,
        isFile: false,
        isDirectory: true,
      });
    });

    it("reports the modification time and owner of an entry", async ({ dir }) => {
      await writeFile(join(dir, "f"), "x");
      const native = await stat(join(dir, "f"));

      const entry = await new Folder(dir).stat("f");

      expect([entry?.mtimeMs, entry?.uid]).toEqual([native.mtimeMs, native.uid]);
    });

    it("answers undefined for a missing path", async ({ dir }) => {
      expect(await new Folder(dir).stat("missing")).toBeUndefined();
    });

    it.skipIf(process.platform === "win32")(
      "follows a link that stays inside the folder, and says it is a link",
      async ({ dir }) => {
        await writeFile(join(dir, "CLAUDE.md"), "x");
        await symlink("CLAUDE.md", join(dir, "AGENTS.md"));

        const entry = await new Folder(dir).stat("AGENTS.md");

        expect(kindOf(entry)).toEqual({ isLink: true, isFile: true, isDirectory: false });
      },
    );

    it.skipIf(process.platform === "win32")(
      "follows a linked folder that stays inside the folder",
      async ({ dir }) => {
        await mkdir(join(dir, "real"));
        await symlink("real", join(dir, "app"));

        const entry = await new Folder(dir).stat("app");

        expect(kindOf(entry)).toEqual({ isLink: true, isFile: false, isDirectory: true });
      },
    );

    it.skipIf(process.platform === "win32")(
      "describes a link that points outside the folder as the link itself",
      async ({ dir, other }) => {
        await writeFile(join(other, "secret.txt"), "secret");
        await symlink(join(other, "secret.txt"), join(dir, "link"));

        const entry = await new Folder(dir).stat("link");

        expect(kindOf(entry)).toEqual({ isLink: true, isFile: false, isDirectory: false });
      },
    );

    it.skipIf(process.platform === "win32")(
      "answers undefined for a link that points nowhere",
      async ({ dir }) => {
        await symlink(join(dir, "missing"), join(dir, "link"));

        const entry = await new Folder(dir).stat("link");

        expect(entry).toBeUndefined();
      },
    );

    it.skipIf(process.platform === "win32")(
      "answers undefined for a link that points round in a loop",
      async ({ dir }) => {
        await symlink("b", join(dir, "a"));
        await symlink("a", join(dir, "b"));

        const entry = await new Folder(dir).stat("a");

        expect(entry).toBeUndefined();
      },
    );

    it.skipIf(process.platform === "win32")(
      "describes an entry in a folder that is itself reached through a link",
      async ({ dir, other }) => {
        await writeFile(join(other, "a.txt"), "x");
        await symlink(other, join(dir, "linked"));

        const entry = await new Folder(join(dir, "linked")).stat("a.txt");

        expect(kindOf(entry)).toEqual({ isLink: false, isFile: true, isDirectory: false });
      },
    );
  });

  describe("at the top of the disk", () => {
    it.skipIf(process.platform === "win32")(
      "follows a link that stays on the disk",
      async ({ dir }) => {
        await writeFile(join(dir, "f"), "x");
        await symlink("f", join(dir, "l"));
        const real = await realpath(dir);

        const entry = await new Folder(parse(real).root).stat(
          relative(parse(real).root, join(real, "l")),
        );

        expect(kindOf(entry)).toEqual({ isLink: true, isFile: true, isDirectory: false });
      },
    );

    it.skipIf(process.platform === "win32")(
      "follows a link to a folder whose name starts with two dots",
      async ({ dir }) => {
        await mkdir(join(dir, "..data"));
        await writeFile(join(dir, "..data", "a.txt"), "x");
        await symlink("..data", join(dir, "data"));

        expect(await new Folder(dir).readIfExists("data/a.txt")).toBe("x");
      },
    );
  });

  describe("assertWritable", () => {
    it("accepts a folder it can write to", async ({ dir }) => {
      await expect(new Folder(dir).assertWritable(".")).resolves.toBeUndefined();
    });

    it.skipIf(process.platform === "win32" || process.getuid?.() === 0)(
      "refuses a folder it cannot write to",
      async ({ dir }) => {
        await mkdir(join(dir, "locked"));
        await chmod(join(dir, "locked"), 0o500);

        const error = await rejectionOf(() => {
          return new Folder(dir).assertWritable("locked");
        });

        expect(error).toBeInstanceOf(Error);
        expect(error).toMatchObject({ code: "EACCES" });
      },
    );
  });

  describe("chmod", () => {
    it.skipIf(process.platform === "win32")(
      "sets the mode of a file inside the folder",
      async ({ dir }) => {
        await writeFile(join(dir, "a.txt"), "x");

        await new Folder(dir).chmod("a.txt", 0o600);

        expect((await new Folder(dir).stat("a.txt"))?.mode).toBe(0o600);
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses to set the mode through a link that points outside, and leaves the target's mode alone",
      async ({ dir, other }) => {
        await writeFile(join(other, "secret.txt"), "x");
        await chmod(join(other, "secret.txt"), 0o644);
        await symlink(join(other, "secret.txt"), join(dir, "link"));

        const error = await rejectionOf(() => {
          return new Folder(dir).chmod("link", 0o600);
        });

        expect(error).toBeInstanceOf(Error);

        expect(error).toMatchObject({ code: "ELINK" });
        expect((await new Folder(other).stat("secret.txt"))?.mode).toBe(0o644);
      },
    );

    it.skipIf(process.platform === "win32")(
      "sets the mode through a link that stays inside the folder",
      async ({ dir }) => {
        await mkdir(join(dir, "public"));
        await chmod(join(dir, "public"), 0o755);
        await symlink("public", join(dir, ".zitadel"));

        await new Folder(dir).chmod(".zitadel", 0o700);

        expect((await stat(join(dir, "public"))).mode & 0o777).toBe(0o700);
      },
    );

    it.skipIf(process.platform === "win32")(
      "sets the mode of a file its owner cannot read",
      async ({ dir }) => {
        await writeFile(join(dir, "secret"), "x");
        await chmod(join(dir, "secret"), 0o200);

        await new Folder(dir).chmod("secret", 0o600);

        expect((await stat(join(dir, "secret"))).mode & 0o777).toBe(0o600);
      },
    );

    it("refuses a missing path", async ({ dir }) => {
      const error = await rejectionOf(() => {
        return new Folder(dir).chmod("missing", 0o600);
      });

      expect(error).toBeInstanceOf(Error);

      expect(error).toMatchObject({ code: "ENOENT" });
    });
  });

  describe("mkdir", () => {
    it("creates a folder, and the folders above it", async ({ dir }) => {
      await new Folder(dir).mkdir("a/b");

      expect((await new Folder(dir).stat("a/b"))?.isDirectory).toBe(true);
    });

    it("creates a private folder that only its owner may enter", async ({ dir }) => {
      await new Folder(dir).mkdir("private", { private: true });

      expect((await new Folder(dir).stat("private"))?.mode).toBe(0o700);
    });

    it("leaves a folder that already exists alone, with its mode", async ({ dir }) => {
      await mkdir(join(dir, "existing"));
      await chmod(join(dir, "existing"), 0o755);

      await new Folder(dir).mkdir("existing", { private: true });

      expect((await new Folder(dir).stat("existing"))?.mode).toBe(0o755);
    });

    it("refuses to create a folder where a file already is", async ({ dir }) => {
      await writeFile(join(dir, "f"), "x");

      const error = await rejectionOf(() => {
        return new Folder(dir).mkdir("f");
      });

      expect(error).toBeInstanceOf(Error);

      expect(error).toMatchObject({ message: "f exists and is not a folder" });
    });

    it.skipIf(process.platform === "win32")(
      "creates the target of a dangling link that stays in the folder",
      async ({ dir }) => {
        await symlink(join(dir, "missing"), join(dir, "dangling"));

        await new Folder(dir).mkdir("dangling");

        expect((await stat(join(dir, "missing"))).isDirectory()).toBe(true);
      },
    );
  });

  describe("mkdir when the folder itself is missing", () => {
    it("creates the folder itself, and the folder in it", async ({ dir }) => {
      await new Folder(join(dir, "new-app")).mkdir(".zitadel/local");

      expect((await stat(join(dir, "new-app", ".zitadel", "local"))).isDirectory()).toBe(true);
    });
  });

  describe("create", () => {
    it("creates a folder that does not exist, and the folders above it", async ({ dir }) => {
      const target = join(dir, "x", "y");

      const folder = await Folder.create(target);

      expect(folder.rootDir).toBe(target);
      expect((await new Folder(dir).stat("x/y"))?.isDirectory).toBe(true);
    });

    it("leaves a folder that already exists in place", async ({ dir }) => {
      await writeFile(join(dir, "keep.txt"), "x");

      await Folder.create(dir);

      expect(await new Folder(dir).readIfExists("keep.txt")).toBe("x");
    });
  });

  describe("remove", () => {
    it("ignores a missing folder when force is set", async ({ dir }) => {
      await new Folder(join(dir, "missing")).remove("x", { force: true });

      expect(await readdir(dir)).toEqual([]);
    });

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

        expect(await new Folder(outside).readIfExists("keep.txt")).toBe("precious");
        expect(await new Folder(folder).stat("link")).toBeUndefined();
      },
    );

    it("ignores a missing path when force is set", async ({ dir }) => {
      await expect(new Folder(dir).remove("missing", { force: true })).resolves.toBeUndefined();
    });

    it("removes an empty folder without recursive", async ({ dir }) => {
      await mkdir(join(dir, "empty"));

      await new Folder(dir).remove("empty");

      expect(await new Folder(dir).stat("empty")).toBeUndefined();
    });
  });

  describe("move", () => {
    acrossDevices.runIf(ACROSS_DEVICES)(
      "removes what it copied when a copy to another filesystem fails",
      async ({ dir, away }) => {
        await execa("mkfifo", [join(away, "pipe")]);

        await rejectionOf(() => {
          return new Folder("/").move(relative("/", away), relative("/", join(dir, "moved")));
        });

        expect(existsSync(join(dir, "moved"))).toBe(false);
      },
    );

    acrossDevices.runIf(ACROSS_DEVICES)(
      "moves a folder to another filesystem",
      async ({ dir, away }) => {
        await writeFile(join(away, "a.txt"), "moved");

        await new Folder("/").move(relative("/", away), relative("/", join(dir, "moved")));

        expect(await readFile(join(dir, "moved", "a.txt"), "utf8")).toBe("moved");
      },
    );

    it("moves a file to a new name", async ({ dir }) => {
      await writeFile(join(dir, "a.txt"), "x");

      await new Folder(dir).move("a.txt", "b.txt");

      expect(await new Folder(dir).readIfExists("b.txt")).toBe("x");
      expect(await new Folder(dir).stat("a.txt")).toBeUndefined();
    });

    it("refuses to replace a file at the target unless overwrite is set", async ({ dir }) => {
      await writeFile(join(dir, "a.txt"), "new");
      await writeFile(join(dir, "b.txt"), "old");

      await rejectionOf(() => {
        return new Folder(dir).move("a.txt", "b.txt");
      });

      expect(await new Folder(dir).readIfExists("b.txt")).toBe("old");
    });

    it("replaces a file at the target when overwrite is set", async ({ dir }) => {
      await writeFile(join(dir, "a.txt"), "new");
      await writeFile(join(dir, "b.txt"), "old");

      await new Folder(dir).move("a.txt", "b.txt", { overwrite: true });

      expect(await new Folder(dir).readIfExists("b.txt")).toBe("new");
    });
  });

  describe("copyTreeFrom", () => {
    it("copies a nested folder tree into a nested target path", async ({ dir }) => {
      const bundle = join(dir, "bundle");
      const project = join(dir, "project");
      await mkdir(join(bundle, "skill", "sub"), { recursive: true });
      await writeFile(join(bundle, "skill", "sub", "a.txt"), "copied");
      await mkdir(project);

      await new Folder(project).copyTreeFrom(new Folder(bundle), "skill", "agents/skill");

      expect(await new Folder(project).readIfExists("agents/skill/sub/a.txt")).toBe("copied");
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

        expect(error).toMatchObject({ message: expect.stringContaining("not a regular file") });
        expect(await new Folder(project).stat("skill/leak.txt")).toBeUndefined();
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses to copy a tree into a folder that is a link pointing outside",
      async ({ dir, other }) => {
        const bundle = join(dir, "bundle");
        const project = join(dir, "project");
        await mkdir(join(bundle, "skill"), { recursive: true });
        await writeFile(join(bundle, "skill", "a.txt"), "x");
        await mkdir(project);
        await symlink(other, join(project, "linked"));

        const error = await rejectionOf(() => {
          return new Folder(project).copyTreeFrom(new Folder(bundle), "skill", "linked/skill");
        });

        expect(error).toBeInstanceOf(Error);

        expect(error).toMatchObject({ code: "ELINK" });
        expect(await readdir(other)).toEqual([]);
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

        const error = await rejectionOf(() => {
          return new Folder(project).copyTreeFrom(new Folder(bundle), "skill", "skill");
        });

        expect(error).toBeInstanceOf(Error);

        expect(error).toMatchObject({ message: expect.stringContaining("not a regular file") });
        expect(await new Folder(project).readIfExists("skill/installed.txt")).toBe("installed");
      },
    );
  });
  it.skipIf(process.platform === "win32")(
    "writes through a link that points to nothing where the kernel resolves it",
    async ({ dir }) => {
      await mkdir(join(dir, "deep", "dir"), { recursive: true });
      await symlink(join("deep", "dir"), join(dir, "l"));
      await symlink("l/../x", join(dir, "a"));

      await new Folder(dir).writeText("a", "hi");

      expect(await readFile(join(dir, "deep", "x"), "utf8")).toBe("hi");
    },
  );

  describe("file", () => {
    it.skipIf(process.platform === "win32")(
      "reads a file through a link that points outside its own folder",
      async ({ dir, other }) => {
        await writeFile(join(other, ".env"), "A=1");
        await symlink(join(other, ".env"), join(dir, ".env"));

        const text = await Folder.file(join(dir, ".env")).readIfExists();

        expect(text).toBe("A=1");
      },
    );

    it.skipIf(process.platform === "win32")(
      "describes a folder reached through a link that points outside its parent",
      async ({ dir, other }) => {
        await symlink(other, join(dir, "app"));

        const entry = await Folder.file(join(dir, "app")).stat();

        expect(kindOf(entry)).toEqual({ isLink: false, isFile: false, isDirectory: true });
      },
    );

    it("refuses to read a file larger than the size it is given", async ({ dir }) => {
      await writeFile(join(dir, "big.json"), "12345");

      const error = await rejectionOf(() => {
        return Folder.file(join(dir, "big.json")).readIfExists({ maxBytes: 4 });
      });

      expect(error).toMatchObject({ code: "EFBIG" });
    });

    it.skipIf(process.platform !== "linux")(
      "refuses a file that holds more than the size it is given though it reports less",
      async () => {
        const error = await rejectionOf(() => {
          return Folder.file("/proc/self/status").readIfExists({ maxBytes: 4 });
        });

        expect(error).toMatchObject({ code: "EFBIG" });
      },
    );

    it("refuses a credential larger than the size it is given", async ({ dir }) => {
      await writeFile(join(dir, "secret"), "12345");

      const error = await rejectionOf(() => {
        return Folder.file(join(dir, "secret")).readIfExists({ credential: true, maxBytes: 4 });
      });

      expect(error).toMatchObject({ code: "EFBIG" });
    });

    it("reads a file as large as the size it is given", async ({ dir }) => {
      await writeFile(join(dir, "small.json"), "1234");

      const text = await Folder.file(join(dir, "small.json")).readIfExists({ maxBytes: 4 });

      expect(text).toBe("1234");
    });

    it("answers undefined for a missing file", async ({ dir }) => {
      const entry = await Folder.file(join(dir, "missing")).stat();

      expect(entry).toBeUndefined();
    });

    it.skipIf(process.platform === "win32")(
      "writes the file a link reaches when it points outside its own folder",
      async ({ dir, other }) => {
        await writeFile(join(other, "credentials.json"), "old");
        await symlink(join(other, "credentials.json"), join(dir, "credentials.json"));

        await Folder.file(join(dir, "credentials.json")).writeText("new", {
          mode: 0o600,
          atomic: true,
        });

        expect(await readFile(join(other, "credentials.json"), "utf8")).toBe("new");
      },
    );

    it.skipIf(process.platform === "win32")(
      "keeps the link when it writes the file the link reaches",
      async ({ dir, other }) => {
        await writeFile(join(other, "credentials.json"), "old");
        await symlink(join(other, "credentials.json"), join(dir, "credentials.json"));

        await Folder.file(join(dir, "credentials.json")).writeText("new", { atomic: true });

        expect((await lstat(join(dir, "credentials.json"))).isSymbolicLink()).toBe(true);
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses to write a credential through a link that points outside its own folder",
      async ({ dir, other }) => {
        await writeFile(join(other, "secret"), "theirs");
        await symlink(join(other, "secret"), join(dir, "secret"));

        const error = await rejectionOf(() => {
          return Folder.file(join(dir, "secret")).writeText("ours", { credential: true });
        });

        expect(error).toMatchObject({ code: "ELINK" });
      },
    );

    it.skipIf(process.platform === "win32")(
      "sets the mode through a link out of its own folder, as stat reads through it",
      async ({ dir }) => {
        await mkdir(join(dir, "store"));
        await mkdir(join(dir, ".zitadel"));
        await writeFile(join(dir, "store", "secret"), "x", { mode: 0o644 });
        await symlink(join("..", "store", "secret"), join(dir, ".zitadel", "secret"));

        await Folder.file(join(dir, ".zitadel", "secret")).chmod(0o600);

        expect((await stat(join(dir, "store", "secret"))).mode & 0o777).toBe(0o600);
      },
    );

    it.skipIf(process.platform === "win32")(
      "refuses to set a credential's mode through a link",
      async ({ dir }) => {
        await writeFile(join(dir, "real"), "x");
        await symlink("real", join(dir, "secret"));

        const error = await rejectionOf(() => {
          return Folder.file(join(dir, "secret")).chmod(0o600, { credential: true });
        });

        expect(error).toMatchObject({ code: "ELINK" });
      },
    );

    it("names the path it was given when it reads a folder", async ({ dir }) => {
      const error = await rejectionOf(() => {
        return Folder.file(dir).readIfExists();
      });

      expect(error).toMatchObject({ message: `${dir} is a folder, not a file` });
    });

    it.skipIf(process.platform === "win32")(
      "refuses to read a credential through a link",
      async ({ dir }) => {
        await writeFile(join(dir, "real.json"), "{}");
        await symlink("real.json", join(dir, "credentials.json"));

        const error = await rejectionOf(() => {
          return Folder.file(join(dir, "credentials.json")).readIfExists({ credential: true });
        });

        expect(error).toMatchObject({ code: "ELINK" });
      },
    );

    it.skipIf(process.platform === "win32")(
      "answers undefined for a path whose links go round in a loop",
      async ({ dir }) => {
        await symlink("b", join(dir, "a"));
        await symlink("a", join(dir, "b"));

        expect(await Folder.file(join(dir, "a")).stat()).toBeUndefined();
      },
    );
  });
});

/**
 * The kind of an entry, so a test compares the three flags whole.
 *
 * @param entry - What {@link Folder.stat} answered.
 * @returns Whether it is a link, a file and a folder.
 */
function kindOf(
  entry: FolderEntry | undefined,
): Pick<FolderEntry, "isLink" | "isFile" | "isDirectory"> | undefined {
  if (entry === undefined) {
    return undefined;
  }
  return { isLink: entry.isLink, isFile: entry.isFile, isDirectory: entry.isDirectory };
}
