import { basename, dirname, join } from "node:path";

import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";

import { Folder } from "@/lib/folder";
import { ZitadelError } from "@/lib/errors";
import { FileWriter } from "@/lib/orca/patchers/rule/file-writer/index";
import type { ScaffoldPlan } from "@/lib/orca/patchers/rule/file-writer/types";
import { rejectionOf } from "@tests/helpers/thrown-value";

function plan(...ops: ScaffoldPlan["ops"]): ScaffoldPlan {
  return { ops, summary: [] };
}

function scaffold(
  scaffoldPlan: ScaffoldPlan,
  options: { cwd: string; dryRun: boolean; force: boolean },
) {
  return new FileWriter(options).scaffold(scaffoldPlan);
}

/** A rule whose entry is its path, so the text a test finds is the rule it gave. */
const ENV_LOCAL = { path: ".env.local", ignored: true, entry: ".env.local" } as const;

/** A rule met by ignoring the directory its path lies in. */
const ZITADEL_DIRECTORY = { path: ".zitadel/secret", ignored: true, entry: ".zitadel" } as const;

describe("scaffold - mkdir", () => {
  it("creates a directory recursively and reports it as a dir row, not a written file", async ({
    dir,
  }) => {
    const result = await scaffold(plan({ kind: "mkdir", path: "a/b/c" }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    expect(result.files).toEqual([{ path: join(dir, "a/b/c"), kind: "dir", action: "create" }]);
    expect(result.filesWritten).toEqual([]);
    expect((await new Folder(dir).stat("a/b/c"))?.isDirectory).toBe(true);
  });

  it("does not touch disk on dry-run but still records the row", async ({ dir }) => {
    const result = await scaffold(plan({ kind: "mkdir", path: "made-up" }), {
      cwd: dir,
      dryRun: true,
      force: false,
    });
    expect(result.dryRun).toBe(true);
    expect(result.files).toEqual([{ path: join(dir, "made-up"), kind: "dir", action: "create" }]);
  });

  it("reports an already-existing directory as skipped", async ({ dir }) => {
    await scaffold(plan({ kind: "mkdir", path: "app" }), { cwd: dir, dryRun: false, force: false });
    const second = await scaffold(plan({ kind: "mkdir", path: "app" }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    expect(second.files).toEqual([]);
    expect(second.filesSkipped).toEqual([join(dir, "app")]);
  });

  it("never reports mode healing on win32, where POSIX modes are not implemented", async ({
    dir,
    terminal,
  }) => {
    await scaffold(plan({ kind: "mkdir", path: "vault", mode: 0o755 }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    terminal.platform("win32");

    const rerun = await scaffold(plan({ kind: "mkdir", path: "vault", mode: 0o700 }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });

    expect(rerun.files).toEqual([]);
    expect(rerun.filesSkipped).toEqual([join(dir, "vault")]);
  });

  it("reports a permission repair on an existing directory as an update, not a skip", async ({
    dir,
  }) => {
    await scaffold(plan({ kind: "mkdir", path: "vault", mode: 0o755 }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    const healed = await scaffold(plan({ kind: "mkdir", path: "vault", mode: 0o700 }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    expect(healed.files).toEqual([{ path: join(dir, "vault"), kind: "dir", action: "update" }]);
    expect(healed.filesSkipped).toEqual([]);
    expect((await new Folder(dir).stat("vault"))?.mode).toBe(0o700);

    const settled = await scaffold(plan({ kind: "mkdir", path: "vault", mode: 0o700 }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    expect(settled.files).toEqual([]);
    expect(settled.filesSkipped).toEqual([join(dir, "vault")]);
  });
});

describe("scaffold - write", () => {
  it("writes a new file with the given contents", async ({ dir }) => {
    const target = join(dir, "src/login/page.tsx");
    const result = await scaffold(
      plan({ kind: "write", path: "src/login/page.tsx", contents: "hello world" }),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.filesWritten).toContain(target);
    expect(result.filesSkipped).toEqual([]);
    expect(await new Folder(dirname(target)).readIfExists(basename(target))).toBe("hello world");
  });

  it("is idempotent: a second run skips the unchanged file", async ({ dir }) => {
    const op: ScaffoldPlan["ops"][number] = {
      kind: "write",
      path: "page.tsx",
      contents: "stable",
    };
    await scaffold(plan(op), { cwd: dir, dryRun: false, force: false });
    const second = await scaffold(plan(op), { cwd: dir, dryRun: false, force: false });
    expect(second.filesWritten).toEqual([]);
    expect(second.filesSkipped).toEqual([join(dir, "page.tsx")]);
  });

  it("edits the first candidate that exists without reading the ones after it", async ({ dir }) => {
    await new Folder(dir).writeText("vite.config.ts", "before");
    await new Folder(dir).mkdir("vite.config.js");

    await scaffold(
      plan({ kind: "edit", path: ["vite.config.ts", "vite.config.js"], edit: (s) => `${s}!` }),
      { cwd: dir, dryRun: false, force: false },
    );

    expect(await new Folder(dir).readIfExists("vite.config.ts")).toBe("before!");
  });

  it("throws E_CONFLICT when overwriting a different existing file without force", async ({
    dir,
  }) => {
    await new Folder(dir).writeText("page.tsx", "user-authored");
    const caught = await rejectionOf(() =>
      scaffold(plan({ kind: "write", path: "page.tsx", contents: "managed" }), {
        cwd: dir,
        dryRun: false,
        force: false,
      }),
    );
    expect(caught).toBeInstanceOf(ZitadelError);
    expect((caught as ZitadelError).code).toBe("E_CONFLICT");
    // file left untouched
    expect(await new Folder(dir).readIfExists("page.tsx")).toBe("user-authored");
  });

  it("overwrites an existing file when force is set", async ({ dir }) => {
    await new Folder(dir).writeText("page.tsx", "old");
    const result = await scaffold(plan({ kind: "write", path: "page.tsx", contents: "new" }), {
      cwd: dir,
      dryRun: false,
      force: true,
    });
    expect(result.filesWritten).toContain(join(dir, "page.tsx"));
    expect(await new Folder(dir).readIfExists("page.tsx")).toBe("new");
  });

  it("does not write to disk on dry-run", async ({ dir }) => {
    const result = await scaffold(plan({ kind: "write", path: "page.tsx", contents: "x" }), {
      cwd: dir,
      dryRun: true,
      force: false,
    });
    expect(result.filesWritten).toContain(join(dir, "page.tsx"));
    expect(await new Folder(dir).stat("page.tsx")).toBeUndefined();
  });

  it("skips an identical file on dry-run rather than reporting a write", async ({ dir }) => {
    await new Folder(dir).writeText("page.tsx", "same");
    const result = await scaffold(plan({ kind: "write", path: "page.tsx", contents: "same" }), {
      cwd: dir,
      dryRun: true,
      force: false,
    });
    expect(result.filesSkipped).toEqual([join(dir, "page.tsx")]);
    expect(result.filesWritten).toEqual([]);
  });
});

describe("scaffold - append", () => {
  it("creates the file and appends contents when missing", async ({ dir }) => {
    const result = await scaffold(plan({ kind: "append", path: "notes.txt", contents: "line-1" }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    expect(result.filesWritten).toContain(join(dir, "notes.txt"));
    expect(await new Folder(dir).readIfExists("notes.txt")).toBe("line-1");
  });

  it("appends to existing content with a separating newline", async ({ dir }) => {
    await new Folder(dir).writeText("notes.txt", "first");
    await scaffold(plan({ kind: "append", path: "notes.txt", contents: "second" }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    expect(await new Folder(dir).readIfExists("notes.txt")).toBe("first\nsecond");
  });

  it("skips when ifMissing marker is already present", async ({ dir }) => {
    await new Folder(dir).writeText("notes.txt", "already has MARKER here");
    const result = await scaffold(
      plan({ kind: "append", path: "notes.txt", contents: "x", ifMissing: "MARKER" }),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.filesSkipped).toEqual([join(dir, "notes.txt")]);
    expect(await new Folder(dir).readIfExists("notes.txt")).toBe("already has MARKER here");
  });
});

describe("scaffold - merge-env", () => {
  it("creates an env file with the given entries", async ({ dir }) => {
    await scaffold(
      plan({ kind: "merge-env", path: ".env.local", entries: { FOO: "1", BAR: "2" } }),
      { cwd: dir, dryRun: false, force: false },
    );
    const text = (await new Folder(dir).readIfExists(".env.local")) ?? "";
    expect(text).toContain("FOO=1");
    expect(text).toContain("BAR=2");
  });

  it("creates the file with the requested mode", async ({ dir }) => {
    await scaffold(
      plan({ kind: "merge-env", path: ".env.local", entries: { FOO: "1" }, mode: 0o600 }),
      { cwd: dir, dryRun: false, force: false },
    );
    expect((await new Folder(dir).stat(".env.local"))?.mode).toBe(0o600);
  });

  it("only adds keys not already present", async ({ dir }) => {
    await new Folder(dir).writeText(".env.local", "FOO=existing\n");
    await scaffold(
      plan({ kind: "merge-env", path: ".env.local", entries: { FOO: "new", BAZ: "3" } }),
      { cwd: dir, dryRun: false, force: false },
    );
    const text = (await new Folder(dir).readIfExists(".env.local")) ?? "";
    expect(text).toContain("FOO=existing");
    expect(text).not.toContain("FOO=new");
    expect(text).toContain("BAZ=3");
  });

  it("replaces an existing value in place when told to overwrite", async ({ dir }) => {
    await new Folder(dir).writeText(".env.local", "# kept\nFOO=stale\nOTHER=1\n");
    await scaffold(
      plan({ kind: "merge-env", path: ".env.local", entries: { FOO: "fresh" }, overwrite: true }),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(await new Folder(dir).readIfExists(".env.local")).toBe("# kept\nFOO=fresh\nOTHER=1\n");
  });

  it("quotes a value that would not read back bare", async ({ dir }) => {
    await scaffold(plan({ kind: "merge-env", path: ".env.local", entries: { SECRET: "a#b" } }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    expect(await new Folder(dir).readIfExists(".env.local")).toContain("SECRET='a#b'");
  });

  it("leaves the file alone under --dry-run even when told to overwrite", async ({ dir }) => {
    await new Folder(dir).writeText(".env.local", "FOO=stale\n");
    await scaffold(
      plan({ kind: "merge-env", path: ".env.local", entries: { FOO: "fresh" }, overwrite: true }),
      { cwd: dir, dryRun: true, force: false },
    );
    expect(await new Folder(dir).readIfExists(".env.local")).toBe("FOO=stale\n");
  });

  it("writes the comment above the entries once, and not again on a later merge", async ({
    dir,
  }) => {
    const op = {
      kind: "merge-env" as const,
      path: ".env.local",
      comment: ["Any NEXTGEN_* variable here configures the local server.", "Second line."],
      entries: { FOO: "1" },
    };
    await scaffold(plan(op), { cwd: dir, dryRun: false, force: false });
    expect(await new Folder(dir).readIfExists(".env.local")).toBe(
      "# Any NEXTGEN_* variable here configures the local server.\n# Second line.\nFOO=1\n",
    );

    await scaffold(plan({ ...op, entries: { BAR: "2" } }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    const text = (await new Folder(dir).readIfExists(".env.local")) ?? "";
    expect(text.match(/# Any NEXTGEN_/g)).toHaveLength(1);
    expect(text).toContain("BAR=2");
  });

  it("skips when every key is already present", async ({ dir }) => {
    await new Folder(dir).writeText(".env.local", "FOO=1\n");
    const result = await scaffold(
      plan({ kind: "merge-env", path: ".env.local", entries: { FOO: "anything" } }),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.filesSkipped).toEqual([join(dir, ".env.local")]);
  });

  it("re-asserts the mode when rewriting an existing secret-bearing file at a loose mode", async ({
    dir,
  }) => {
    await new Folder(dir).writeText(".env.development.local", "FOO=1\n", { mode: 0o644 });
    await scaffold(
      plan({
        kind: "merge-env",
        path: ".env.development.local",
        entries: { BAR: "2" },
        mode: 0o600,
      }),
      { cwd: dir, dryRun: false, force: false },
    );
    expect((await new Folder(dir).stat(".env.development.local"))?.mode).toBe(0o600);
  });

  it("re-asserts the mode even when there is nothing to add", async ({ dir }) => {
    await new Folder(dir).writeText(".env.development.local", "FOO=1\n", { mode: 0o644 });
    const result = await scaffold(
      plan({
        kind: "merge-env",
        path: ".env.development.local",
        entries: { FOO: "1" },
        mode: 0o600,
      }),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.filesSkipped).toEqual([join(dir, ".env.development.local")]);
    expect((await new Folder(dir).stat(".env.development.local"))?.mode).toBe(0o600);
  });
});

describe("scaffold - merge-json", () => {
  it("creates a JSON file from the patch when none exists", async ({ dir }) => {
    await scaffold(
      plan({
        kind: "merge-json",
        path: "tsconfig.json",
        patch: { compilerOptions: { strict: true } },
      }),
      { cwd: dir, dryRun: false, force: false },
    );
    const parsed = JSON.parse((await new Folder(dir).readIfExists("tsconfig.json")) ?? "") as {
      compilerOptions: { strict: boolean };
    };
    expect(parsed.compilerOptions.strict).toBe(true);
  });

  it("deep-merges into existing JSON, preserving untouched keys", async ({ dir }) => {
    await new Folder(dir).writeText(
      "tsconfig.json",
      JSON.stringify({ compilerOptions: { target: "es2020" }, include: ["src"] }),
    );
    await scaffold(
      plan({
        kind: "merge-json",
        path: "tsconfig.json",
        patch: { compilerOptions: { strict: true } },
      }),
      { cwd: dir, dryRun: false, force: false },
    );
    const parsed = JSON.parse((await new Folder(dir).readIfExists("tsconfig.json")) ?? "") as {
      compilerOptions: { target: string; strict: boolean };
      include: string[];
    };
    expect(parsed.compilerOptions.target).toBe("es2020");
    expect(parsed.compilerOptions.strict).toBe(true);
    expect(parsed.include).toEqual(["src"]);
  });

  it("is idempotent: re-merging the same patch skips", async ({ dir }) => {
    const p = plan({
      kind: "merge-json",
      path: "tsconfig.json",
      patch: { compilerOptions: { strict: true } },
    });
    await scaffold(p, { cwd: dir, dryRun: false, force: false });
    const second = await scaffold(p, { cwd: dir, dryRun: false, force: false });
    expect(second.filesSkipped).toEqual([join(dir, "tsconfig.json")]);
    expect(second.filesWritten).toEqual([]);
  });
});

describe("scaffold - append-gitignore", () => {
  it("creates .gitignore with the entries", async ({ dir }) => {
    await scaffold(plan({ kind: "append-gitignore", rules: [ENV_LOCAL, ZITADEL_DIRECTORY] }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    const text = (await new Folder(dir).readIfExists(".gitignore")) ?? "";
    expect(text).toContain(".env.local");
    expect(text).toContain(".zitadel");
  });

  it("only appends entries not already listed", async ({ dir }) => {
    await new Folder(dir).writeText(".gitignore", ".env.local\nnode_modules\n");
    await scaffold(plan({ kind: "append-gitignore", rules: [ENV_LOCAL, ZITADEL_DIRECTORY] }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    const text = (await new Folder(dir).readIfExists(".gitignore")) ?? "";
    expect(text.match(/\.env\.local/g)).toHaveLength(1);
    expect(text).toContain(".zitadel");
  });

  it("skips when all entries are present", async ({ dir }) => {
    await new Folder(dir).writeText(".gitignore", ".zitadel\n");
    const result = await scaffold(plan({ kind: "append-gitignore", rules: [ZITADEL_DIRECTORY] }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    expect(result.filesSkipped).toEqual([join(dir, ".gitignore")]);
  });
});

async function readPackageJson(dir: string): Promise<Record<string, Record<string, string>>> {
  return JSON.parse((await new Folder(dir).readIfExists("package.json")) ?? "") as Record<
    string,
    Record<string, string>
  >;
}

describe("scaffold - add-dep", () => {
  it("adds a dependency to package.json and records it in depsAdded", async ({ dir }) => {
    await new Folder(dir).writeText("package.json", JSON.stringify({ name: "demo" }));
    const result = await scaffold(
      plan({ kind: "add-dep", name: "@zitadel/sdk-next", version: "1.2.3" }),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.depsAdded).toEqual(["@zitadel/sdk-next"]);
    const parsed = JSON.parse((await new Folder(dir).readIfExists("package.json")) ?? "") as {
      dependencies: Record<string, string>;
    };
    expect(parsed.dependencies["@zitadel/sdk-next"]).toBe("1.2.3");
  });

  it("adds to devDependencies when dev is set", async ({ dir }) => {
    await new Folder(dir).writeText("package.json", JSON.stringify({ name: "demo" }));
    await scaffold(plan({ kind: "add-dep", name: "typescript", version: "5.0.0", dev: true }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    const parsed = JSON.parse((await new Folder(dir).readIfExists("package.json")) ?? "") as {
      devDependencies: Record<string, string>;
    };
    expect(parsed.devDependencies.typescript).toBe("5.0.0");
  });

  // A package in both sections is never intended; Qwik's starter vite.config.ts
  // throws on start when it sees one.
  it("moves a devDependencies entry into dependencies instead of duplicating it", async ({
    dir,
  }) => {
    await new Folder(dir).writeText(
      "package.json",
      JSON.stringify({
        name: "demo",
        devDependencies: { "@zitadel/sdk-qwik": "^1.0.0", other: "1.0.0" },
      }),
    );

    await scaffold(plan({ kind: "add-dep", name: "@zitadel/sdk-qwik", version: "alpha" }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });

    const parsed = await readPackageJson(dir);
    expect({ dependencies: parsed.dependencies, devDependencies: parsed.devDependencies }).toEqual({
      dependencies: { "@zitadel/sdk-qwik": "alpha" },
      devDependencies: { other: "1.0.0" },
    });
  });

  it("moves an entry already at the requested version out of devDependencies", async ({ dir }) => {
    await new Folder(dir).writeText(
      "package.json",
      JSON.stringify({
        name: "demo",
        dependencies: { "@zitadel/sdk-qwik": "alpha" },
        devDependencies: { "@zitadel/sdk-qwik": "alpha" },
      }),
    );

    await scaffold(plan({ kind: "add-dep", name: "@zitadel/sdk-qwik", version: "alpha" }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });

    expect((await readPackageJson(dir)).devDependencies).toEqual({});
  });

  it("keeps a runtime dependency in dependencies when a dev add arrives", async ({ dir }) => {
    const original = JSON.stringify({
      name: "demo",
      dependencies: { "@zitadel/sdk-qwik": "^1.0.0", other: "1.0.0" },
    });
    await new Folder(dir).writeText("package.json", original);

    await scaffold(
      plan({ kind: "add-dep", name: "@zitadel/sdk-qwik", version: "alpha", dev: true }),
      { cwd: dir, dryRun: false, force: false },
    );

    expect(await new Folder(dir).readIfExists("package.json")).toBe(original);
  });

  it.for(["peerDependencies", "optionalDependencies"] as const)(
    "leaves a %s entry alone when adding the dependency",
    async (section, { dir }) => {
      await new Folder(dir).writeText(
        "package.json",
        JSON.stringify({ name: "demo", [section]: { "@zitadel/sdk-qwik": "^1.0.0" } }),
      );

      await scaffold(plan({ kind: "add-dep", name: "@zitadel/sdk-qwik", version: "alpha" }), {
        cwd: dir,
        dryRun: false,
        force: false,
      });

      const parsed = await readPackageJson(dir);
      expect({ [section]: parsed[section], dependencies: parsed.dependencies }).toEqual({
        [section]: { "@zitadel/sdk-qwik": "^1.0.0" },
        dependencies: { "@zitadel/sdk-qwik": "alpha" },
      });
    },
  );

  it("skips when the dependency is already at the requested version", async ({ dir }) => {
    await new Folder(dir).writeText(
      "package.json",
      JSON.stringify({ name: "demo", dependencies: { foo: "1.0.0" } }),
    );
    const result = await scaffold(plan({ kind: "add-dep", name: "foo", version: "1.0.0" }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    expect(result.filesSkipped).toEqual([join(dir, "package.json")]);
    expect(result.depsAdded).toEqual([]);
  });

  it("throws E_VALIDATION when package.json is missing", async ({ dir }) => {
    const caught = await rejectionOf(() =>
      scaffold(plan({ kind: "add-dep", name: "foo", version: "1.0.0" }), {
        cwd: dir,
        dryRun: false,
        force: false,
      }),
    );
    expect(caught).toBeInstanceOf(ZitadelError);
    expect((caught as ZitadelError).code).toBe("E_VALIDATION");
  });

  it("records the dep but does not write on dry-run", async ({ dir }) => {
    await new Folder(dir).writeText("package.json", JSON.stringify({ name: "demo" }));
    const result = await scaffold(plan({ kind: "add-dep", name: "foo", version: "1.0.0" }), {
      cwd: dir,
      dryRun: true,
      force: false,
    });
    expect(result.depsAdded).toEqual(["foo"]);
    const parsed = JSON.parse((await new Folder(dir).readIfExists("package.json")) ?? "") as {
      dependencies?: Record<string, string>;
    };
    expect(parsed.dependencies).toBeUndefined();
  });
});

describe("scaffold - edit", () => {
  it("runs the transform on the file contents and writes the result", async ({ dir }) => {
    const target = join(dir, "vite.config.ts");
    await new Folder(dirname(target)).writeText(basename(target), "export default {}");
    const result = await scaffold(
      plan({ kind: "edit", path: "vite.config.ts", edit: (s) => `${s}\n// edited` }),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.filesWritten).toEqual([target]);
    expect(await new Folder(dirname(target)).readIfExists(basename(target))).toBe(
      "export default {}\n// edited",
    );
  });

  it("edits the first existing candidate from a priority list", async ({ dir }) => {
    await new Folder(dir).writeText("vite.config.js", "js");
    const result = await scaffold(
      plan({
        kind: "edit",
        path: ["vite.config.ts", "vite.config.js"],
        edit: (s) => `${s}!`,
      }),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.filesWritten).toEqual([join(dir, "vite.config.js")]);
    expect(await new Folder(dir).readIfExists("vite.config.js")).toBe("js!");
    expect(await new Folder(dir).stat("vite.config.ts")).toBeUndefined();
  });

  it("passes undefined to the transform and writes the first candidate when none exist", async ({
    dir,
  }) => {
    const result = await scaffold(
      plan({
        kind: "edit",
        path: ["vite.config.ts", "vite.config.js"],
        edit: (s) => (s === undefined ? "created" : "wrong"),
      }),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.filesWritten).toEqual([join(dir, "vite.config.ts")]);
    expect(await new Folder(dir).readIfExists("vite.config.ts")).toBe("created");
  });

  it("skips when the transform leaves the contents unchanged", async ({ dir }) => {
    const target = join(dir, "vite.config.ts");
    await new Folder(dirname(target)).writeText(basename(target), "untouched");
    const result = await scaffold(
      plan({ kind: "edit", path: "vite.config.ts", edit: (s) => s ?? "" }),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.filesSkipped).toEqual([target]);
    expect(result.filesWritten).toEqual([]);
  });

  it("does not write to disk on dry-run but reports the path", async ({ dir }) => {
    await new Folder(dir).writeText("vite.config.ts", "before");
    const result = await scaffold(
      plan({ kind: "edit", path: "vite.config.ts", edit: () => "after" }),
      { cwd: dir, dryRun: true, force: false },
    );
    expect(result.filesWritten).toEqual([join(dir, "vite.config.ts")]);
    expect(await new Folder(dir).readIfExists("vite.config.ts")).toBe("before");
  });

  it("preserves the existing file's mode across the temp-file swap", async ({ dir }) => {
    const target = join(dir, "hook.cjs");
    await new Folder(dirname(target)).writeText(basename(target), "old", { mode: 0o755 });
    await scaffold(plan({ kind: "edit", path: "hook.cjs", edit: () => "new" }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    expect((await new Folder(dirname(target)).stat(basename(target)))?.mode).toBe(0o755);
  });
});

describe("scaffold - multi-op plans", () => {
  it("applies ops in order and aggregates the result", async ({ dir }) => {
    await new Folder(dir).writeText("package.json", JSON.stringify({ name: "demo" }));
    const result = await scaffold(
      plan(
        { kind: "mkdir", path: "app/login" },
        { kind: "write", path: "app/login/page.tsx", contents: "<page />" },
        { kind: "append-gitignore", rules: [ZITADEL_DIRECTORY] },
        { kind: "add-dep", name: "sdk", version: "1.0.0" },
      ),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.files).toContainEqual({
      path: join(dir, "app/login"),
      kind: "dir",
      action: "create",
    });
    expect(result.filesWritten).not.toContain(join(dir, "app/login"));
    expect(result.filesWritten).toContain(join(dir, "app/login/page.tsx"));
    expect(result.filesWritten).toContain(join(dir, ".gitignore"));
    expect(result.depsAdded).toEqual(["sdk"]);
    expect(await new Folder(dir).readIfExists("app/login/page.tsx")).toBe("<page />");
  });

  it("is fully idempotent: re-running a complete plan writes nothing new", async ({ dir }) => {
    await new Folder(dir).writeText("package.json", JSON.stringify({ name: "demo" }));
    const full = plan(
      { kind: "mkdir", path: "app" },
      { kind: "write", path: "app/page.tsx", contents: "<page />" },
      { kind: "merge-env", path: ".env.local", entries: { FOO: "1" } },
      { kind: "append-gitignore", rules: [ZITADEL_DIRECTORY] },
      { kind: "add-dep", name: "sdk", version: "1.0.0" },
    );
    await scaffold(full, { cwd: dir, dryRun: false, force: false });
    const second = await scaffold(full, { cwd: dir, dryRun: false, force: false });
    expect(second.files).toEqual([]);
    expect(second.filesWritten).toEqual([]);
    expect(second.filesSkipped).toContain(join(dir, "app"));
    expect(second.filesSkipped).toContain(join(dir, "app/page.tsx"));
    expect(second.filesSkipped).toContain(join(dir, ".env.local"));
    expect(second.filesSkipped).toContain(join(dir, ".gitignore"));
    expect(second.filesSkipped).toContain(join(dir, "package.json"));
  });
});

describe("scaffold - reporting", () => {
  it("deduplicates a path touched by several ops, keeping the net action", async ({ dir }) => {
    // Mirrors the real plan shape: the base ops and the framework ops both
    // merge into the same env file on a fresh project.
    const result = await scaffold(
      plan(
        { kind: "merge-env", path: ".env.local", entries: { FOO: "1" } },
        { kind: "merge-env", path: ".env.local", entries: { BAR: "2" } },
      ),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.files).toEqual([
      { path: join(dir, ".env.local"), kind: "file", action: "create" },
    ]);
    expect(result.filesWritten).toEqual([join(dir, ".env.local")]);
    const text = (await new Folder(dir).readIfExists(".env.local")) ?? "";
    expect(text).toContain("FOO=1");
    expect(text).toContain("BAR=2");
  });

  it("does not report a path as skipped when another op wrote it in the same run", async ({
    dir,
  }) => {
    const result = await scaffold(
      plan(
        { kind: "merge-env", path: ".env.local", entries: { FOO: "1" } },
        // Second op adds nothing new — alone it would count as a skip.
        { kind: "merge-env", path: ".env.local", entries: { FOO: "ignored" } },
      ),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.filesWritten).toEqual([join(dir, ".env.local")]);
    expect(result.filesSkipped).toEqual([]);
  });

  it("distinguishes created files from updated ones", async ({ dir }) => {
    await new Folder(dir).writeText(".gitignore", "node_modules\n");
    const result = await scaffold(
      plan(
        { kind: "write", path: "app/page.tsx", contents: "<page />" },
        { kind: "append-gitignore", rules: [ZITADEL_DIRECTORY] },
      ),
      { cwd: dir, dryRun: false, force: false },
    );
    expect(result.files).toContainEqual({
      path: join(dir, "app/page.tsx"),
      kind: "file",
      action: "create",
    });
    expect(result.files).toContainEqual({
      path: join(dir, ".gitignore"),
      kind: "file",
      action: "update",
    });
  });
});

describe("scaffold - add-dep formatting", () => {
  it("changes only the dependency block, byte-for-byte", async ({ dir }) => {
    // Blank line + inline nested objects: the splice must not normalize them.
    const source = `{
  "name": "demo",
  "engines": { "node": ">=20" },

  "scripts": {"dev": "next dev"},
  "dependencies": {
    "next": "^16"
  }
}
`;
    await new Folder(dir).writeText("package.json", source);
    await scaffold(plan({ kind: "add-dep", name: "@zitadel/sdk-next", version: "1.2.3" }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    expect(await new Folder(dir).readIfExists("package.json")).toBe(`{
  "name": "demo",
  "engines": { "node": ">=20" },

  "scripts": {"dev": "next dev"},
  "dependencies": {
    "@zitadel/sdk-next": "1.2.3",
    "next": "^16"
  }
}
`);
  });

  it("preserves the user's key order, indentation, and trailing newline", async ({ dir }) => {
    const source = `{
    "name": "demo",
    "version": "1.0.0",
    "scripts": {
        "dev": "next dev"
    },
    "dependencies": {
        "zzz": "1.0.0",
        "next": "^16"
    }
}
`;
    await new Folder(dir).writeText("package.json", source);
    await scaffold(plan({ kind: "add-dep", name: "@zitadel/sdk-next", version: "1.2.3" }), {
      cwd: dir,
      dryRun: false,
      force: false,
    });
    const text = (await new Folder(dir).readIfExists("package.json")) ?? "";
    const parsed = JSON.parse(text) as { dependencies: Record<string, string> };
    // Top-level order untouched; only the dependency map is name-sorted.
    expect(Object.keys(JSON.parse(text) as Record<string, unknown>)).toEqual([
      "name",
      "version",
      "scripts",
      "dependencies",
    ]);
    expect(Object.keys(parsed.dependencies)).toEqual(["@zitadel/sdk-next", "next", "zzz"]);
    // 4-space indentation and the trailing newline survive.
    expect(text).toContain('\n    "name": "demo"');
    expect(text.endsWith("\n")).toBe(true);
  });
});
