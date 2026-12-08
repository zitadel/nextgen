import { symlink } from "node:fs/promises";
import { basename, dirname, join } from "node:path";

import { Folder } from "@/lib/folder";
import { LocalRuntime } from "@/lib/server";

import { describe, expect, vi } from "vitest";

import { ZitadelError } from "@/lib/errors";
import { inspectScaffoldTarget, isDirectoryOrMissing, Orca } from "@/lib/orca";
import type { Detector } from "@/lib/orca";
import { detectors } from "@/lib/orca/detectors";
import { DEFAULT_DEV_PORT } from "@/lib/orca/detectors/port";
import { patchers } from "@/lib/orca/patchers";
import { scaffolders } from "@/lib/orca/scaffolders";
import { AbstractCLIScaffolder } from "@/lib/orca/scaffolders/cli";
import type { NodeEngines } from "@/lib/orca/scaffolders/node-engines";
import type { Scaffolder } from "@/lib/orca/scaffolders/types";
import { it } from "@tests/fixtures";

vi.mock("execa", () => ({ execaSync: vi.fn(() => ({ failed: true, stdout: "" })) }));

const orca = new Orca(detectors, scaffolders, patchers, LocalRuntime.DIR);

/**
 * Makes a directory with a name npm accepts as a package name.
 *
 * @param parent - The directory to make it in.
 * @returns The new directory, which is the only thing in `parent`.
 */
async function tmpPackageSafe(parent: string): Promise<string> {
  const dir = join(parent, "my-zitadel-app");
  await Folder.create(dir);
  return dir;
}

/**
 * Makes a Next app in a directory.
 *
 * @param cwd - The directory to make the app in, made if it is not there.
 * @returns The directory.
 */
async function nextProject(cwd: string): Promise<string> {
  await Folder.create(join(cwd, "app"));
  await new Folder(cwd).writeText(
    "package.json",
    JSON.stringify({ dependencies: { next: "^15" } }),
  );
  return cwd;
}

describe("Orca selection", () => {
  it("selects the Next scaffolder and patcher", () => {
    expect(orca.scaffolderFor("next").canScaffold("next")).toBe(true);
    expect(orca.patcherFor("next").canPatch("next")).toBe(true);
  });

  it("selects the Nuxt scaffolder and patcher", () => {
    expect(orca.scaffolderFor("nuxt").canScaffold("nuxt")).toBe(true);
    expect(orca.patcherFor("nuxt").canPatch("nuxt")).toBe(true);
  });

  it("selects the React scaffolder and patcher", () => {
    expect(orca.scaffolderFor("react").canScaffold("react")).toBe(true);
    expect(orca.patcherFor("react").canPatch("react")).toBe(true);
  });

  it("selects the Vue scaffolder and patcher", () => {
    expect(orca.scaffolderFor("vue").canScaffold("vue")).toBe(true);
    expect(orca.patcherFor("vue").canPatch("vue")).toBe(true);
  });

  it("selects the Solid scaffolder and patcher", () => {
    expect(orca.scaffolderFor("solid").canScaffold("solid")).toBe(true);
    expect(orca.patcherFor("solid").canPatch("solid")).toBe(true);
  });

  it("selects the Svelte scaffolder and patcher", () => {
    expect(orca.scaffolderFor("svelte").canScaffold("svelte")).toBe(true);
    expect(orca.patcherFor("svelte").canPatch("svelte")).toBe(true);
  });

  it("selects the Qwik scaffolder and patcher", () => {
    expect(orca.scaffolderFor("qwik").canScaffold("qwik")).toBe(true);
    expect(orca.patcherFor("qwik").canPatch("qwik")).toBe(true);
  });

  it("selects the Angular scaffolder and patcher", () => {
    expect(orca.scaffolderFor("angular").canScaffold("angular")).toBe(true);
    expect(orca.patcherFor("angular").canPatch("angular")).toBe(true);
  });

  it("throws E_VALIDATION for an unsupported framework", () => {
    expect(() => orca.scaffolderFor("ember")).toThrowError(/No scaffolder/);
    expect(() => orca.patcherFor("ember")).toThrowError(/No patcher/);
  });

  it("derives available frameworks from the scaffolder registry", () => {
    expect(orca.availableFrameworks().map((choice) => choice.id)).toEqual([
      "next",
      "nuxt",
      "tanstack-start",
      "react",
      "vue",
      "solid-start",
      "solid",
      "sveltekit",
      "svelte",
      "qwik-router",
      "qwik",
      "angular",
    ]);
  });
});

describe("Orca detection", () => {
  it("detects a Next project and extracts facts", async ({ dir }) => {
    const cwd = await nextProject(dir);
    await new Folder(cwd).writeText(
      "package.json",
      JSON.stringify({ scripts: { dev: "next dev -p 4321" }, dependencies: { next: "^15" } }),
    );
    expect(await orca.detect(cwd)).toEqual({
      id: "next",
      appDir: "app",
      devPort: 4321,
      url: "http://localhost:4321",
      versionMajor: 15,
    });
  });

  it("throws E_FRAMEWORK_NOT_DETECTED when nothing matches", async ({ dir }) => {
    await expect(orca.detect(dir)).rejects.toMatchObject({
      code: "E_FRAMEWORK_NOT_DETECTED",
      message: "Could not detect a supported app framework",
      hint: "Run setup from your app project directory, pass --cwd <path-to-app>, or run setup from an empty directory to scaffold a new app.",
    });
  });

  it("throws E_FRAMEWORK_NOT_DETECTED for an unsupported requested framework", async ({ dir }) => {
    await expect(orca.detect(dir, "svelte")).rejects.toMatchObject({
      code: "E_FRAMEWORK_NOT_DETECTED",
    });
  });

  // Not detected would read as a directory to scaffold into, and setup's
  // --force would then scaffold a new app over this one.
  it("refuses a requested framework other than the app's own", async ({ dir }) => {
    await expect(orca.detect(await nextProject(dir), "react")).rejects.toMatchObject({
      code: "E_CONFLICT",
      message: "Setup detects Next.js here, not React (Vite)",
      hint: expect.stringContaining("--framework next"),
      details: { requested: "react", detected: "next" },
    });
  });

  it("reports an app it recognises but does not support, whatever was requested", async ({
    dir,
  }) => {
    const pagesRouter = dir;
    await new Folder(pagesRouter).writeText(
      "package.json",
      JSON.stringify({ dependencies: { next: "^15" } }),
    );

    await expect(orca.detect(pagesRouter, "react")).rejects.toMatchObject({
      code: "E_UNSUPPORTED_PROJECT_SHAPE",
    });
  });

  it("tryDetect returns undefined instead of throwing", async ({ dir, other }) => {
    expect(await orca.tryDetect(dir)).toBeUndefined();
    expect(await orca.tryDetect(await nextProject(other))).toMatchObject({ id: "next" });
  });

  it("treats an empty directory as a fresh scaffold target", async ({ dir }) => {
    expect(await orca.isFreshScaffoldTarget(dir)).toBe(true);
  });

  it("treats a directory holding only what start leaves as fresh", async ({ dir }) => {
    const cwd = dir;
    await new Folder(cwd).writeText(".gitignore", ".zitadel/local/\n");
    await new Folder(cwd).mkdir(".zitadel/local");
    await new Folder(cwd).writeText(".zitadel/local/runtime.json", "{}");

    expect(await orca.isFreshScaffoldTarget(cwd)).toBe(true);

    // After `reset`, the runtime is gone and its parent may stay behind empty.
    await new Folder(cwd).remove(".zitadel/local", { recursive: true });
    expect(await orca.isFreshScaffoldTarget(cwd)).toBe(true);
  });

  it("treats a directory that does not exist yet as empty, without creating it", async ({
    dir,
  }) => {
    const cwd = join(dir, "my-zitadel-app");

    await expect(inspectScaffoldTarget(cwd, LocalRuntime.DIR)).resolves.toEqual({
      scaffoldable: true,
      entries: [],
    });
    expect(await new Folder(dirname(cwd)).stat(basename(cwd))).toBeUndefined();
  });

  it("treats a .gitignore with rules of its own as not fresh, and names only it", async ({
    dir,
  }) => {
    const cwd = dir;
    await new Folder(cwd).writeText(".gitignore", "node_modules\n.zitadel/local/\n");
    await new Folder(cwd).mkdir(".zitadel/local");

    await expect(inspectScaffoldTarget(cwd, LocalRuntime.DIR)).resolves.toEqual({
      scaffoldable: false,
      reason: "Directory is not empty (contains .gitignore).",
      entries: [".gitignore", ".zitadel"],
    });
  });

  it("rejects project state and arbitrary files as fresh scaffold targets", async ({ dir }) => {
    const withSecret = join(dir, "secret");
    await Folder.create(join(withSecret, ".zitadel"));
    await new Folder(withSecret).writeText(".zitadel/secret", "{}");

    const withReadme = join(dir, "readme");
    await Folder.create(withReadme);
    await new Folder(withReadme).writeText("README.md", "not empty");

    const withPackageJson = await nextProject(join(dir, "package"));

    await expect(orca.isFreshScaffoldTarget(withSecret)).resolves.toBe(false);
    await expect(orca.isFreshScaffoldTarget(withReadme)).resolves.toBe(false);
    await expect(orca.isFreshScaffoldTarget(withPackageJson)).resolves.toBe(false);
  });
});

describe("Orca.scaffold", () => {
  // A fake framework so the test exercises the orchestration (guard → run →
  // re-detect) without spawning a real project generator.
  const fakeDetector: Detector = {
    framework: "fake",
    displayName: "Fake",
    versionPackage: "fake",
    versionFloor: "1",
    async detect(cwd) {
      return (await new Folder(cwd).readIfExists("package.json")) === undefined
        ? null
        : { id: "fake", appDir: "app", devPort: 3000, url: "http://localhost:3000" };
    },
  };
  const fakeScaffolder: Scaffolder = {
    displayName: "Fake",
    supportedFrameworks: ["fake"],
    canScaffold: (framework) => framework === "fake",
    async scaffold(cwd) {
      await new Folder(cwd).writeText("package.json", "{}");
    },
  };
  const fakeOrca = new Orca([fakeDetector], [fakeScaffolder], [], LocalRuntime.DIR);

  it("scaffolds into an empty dir and re-detects the result", async ({ dir }) => {
    const cwd = await tmpPackageSafe(dir);
    expect(await fakeOrca.scaffold(cwd, "fake")).toMatchObject({ id: "fake" });
    await expect(new Folder(cwd).readIfExists("package.json")).resolves.toBe("{}");
  });

  it("without force, scaffolds beside the runtime start left and restores it", async ({ dir }) => {
    const cwd = await tmpPackageSafe(dir);
    await new Folder(cwd).writeText(".gitignore", ".zitadel/local/\n");
    await new Folder(cwd).mkdir(".zitadel/local");
    await new Folder(cwd).writeText(
      ".zitadel/local/runtime.json",
      '{"server_url":"http://localhost"}',
    );

    const guardedScaffolder: Scaffolder = {
      ...fakeScaffolder,
      async scaffold(scaffoldCwd) {
        expect(await new Folder(scaffoldCwd).stat(".zitadel")).toBeUndefined();
        expect(await new Folder(scaffoldCwd).stat(".gitignore")).toBeUndefined();
        await new Folder(scaffoldCwd).writeText(".gitignore", "node_modules\n");
        await new Folder(scaffoldCwd).writeText("package.json", "{}");
      },
    };
    const guardedOrca = new Orca([fakeDetector], [guardedScaffolder], [], LocalRuntime.DIR);

    await expect(guardedOrca.scaffold(cwd, "fake")).resolves.toMatchObject({ id: "fake" });
    await expect(new Folder(cwd).readIfExists("package.json")).resolves.toBe("{}");
    // Untouched by the scaffold, so restored verbatim.
    await expect(new Folder(cwd).readIfExists(".zitadel/local/runtime.json")).resolves.toContain(
      "localhost",
    );
    // The scaffold created its own .gitignore, so its content is kept — but the
    // stashed ignore rules are merged back in, so `.zitadel/local/` (which keeps
    // the restored local admin credential out of git) is not silently dropped.
    await expect(new Folder(cwd).readIfExists(".gitignore")).resolves.toBe(
      "node_modules\n.zitadel/local/\n",
    );
  });

  it("with force, scaffolds into a non-empty dir and restores what it did not create", async ({
    dir,
  }) => {
    const cwd = await tmpPackageSafe(dir);
    await new Folder(cwd).writeText("notes.txt", "mine");
    await new Folder(cwd).mkdir(".zitadel/local");

    await expect(fakeOrca.scaffold(cwd, "fake", true)).resolves.toMatchObject({ id: "fake" });
    await expect(new Folder(cwd).readIfExists("package.json")).resolves.toBe("{}");
    await expect(new Folder(cwd).readIfExists("notes.txt")).resolves.toBe("mine");
    expect(await new Folder(cwd).stat(".zitadel/local")).toBeDefined();
  });

  it("scaffolds into a folder with a long name that holds the runtime start left", async ({
    dir,
  }) => {
    const parent = dir;
    const cwd = join(parent, "a".repeat(240));
    await Folder.create(join(cwd, ".zitadel/local"));

    await expect(fakeOrca.scaffold(cwd, "fake")).resolves.toMatchObject({ id: "fake" });
    expect(await new Folder(cwd).stat(".zitadel/local")).toBeDefined();
  });

  it("with force, a failed scaffold rolls back and restores the originals", async ({ dir }) => {
    const cwd = await tmpPackageSafe(dir);
    await new Folder(cwd).writeText("keep.txt", "original");
    await new Folder(cwd).mkdir(".zitadel/local");
    await new Folder(cwd).writeText(
      ".zitadel/local/runtime.json",
      '{"server_url":"http://localhost"}',
    );

    const throwingScaffolder: Scaffolder = {
      ...fakeScaffolder,
      async scaffold(scaffoldCwd) {
        // Write a partial file (even colliding with an original name) then fail.
        await new Folder(scaffoldCwd).writeText("keep.txt", "partial garbage");
        await new Folder(scaffoldCwd).writeText("half-written.txt", "junk");
        throw new ZitadelError("E_VALIDATION", "boom");
      },
    };
    const guardedOrca = new Orca([fakeDetector], [throwingScaffolder], [], LocalRuntime.DIR);

    await expect(guardedOrca.scaffold(cwd, "fake", true)).rejects.toMatchObject({
      code: "E_VALIDATION",
    });
    // Originals are intact and the partial scaffold output is gone.
    await expect(new Folder(cwd).readIfExists("keep.txt")).resolves.toBe("original");
    await expect(new Folder(cwd).readIfExists(".zitadel/local/runtime.json")).resolves.toContain(
      "localhost",
    );
    expect(await new Folder(cwd).stat("half-written.txt")).toBeUndefined();
  });

  it("scaffolds beside the runtime start left without moving it, and leaves nothing behind", async ({
    dir,
  }) => {
    const cwd = await tmpPackageSafe(dir);
    await new Folder(cwd).mkdir(".zitadel/local");
    await new Folder(cwd).writeText(
      ".zitadel/local/runtime.json",
      '{"server_url":"http://localhost"}',
    );
    const ranIn: string[] = [];
    const watchingScaffolder: Scaffolder = {
      ...fakeScaffolder,
      async scaffold(scaffoldCwd) {
        ranIn.push(scaffoldCwd);
        expect(await new Folder(cwd).stat(".zitadel/local/runtime.json")).toBeDefined();
        await new Folder(scaffoldCwd).writeText("package.json", "{}");
      },
    };
    const watchingOrca = new Orca([fakeDetector], [watchingScaffolder], [], LocalRuntime.DIR);

    await watchingOrca.scaffold(cwd, "fake");

    expect(ranIn).toHaveLength(1);
    expect(ranIn[0]).not.toBe(cwd);
    expect(basename(ranIn[0] ?? "")).toBe(basename(cwd));
    expect(await new Folder(dirname(cwd)).list(".")).toEqual([basename(cwd)]);
  });

  it("leaves nothing beside the project when the scaffold fails", async ({ dir }) => {
    const cwd = await tmpPackageSafe(dir);
    await new Folder(cwd).mkdir(".zitadel/local");
    const failingScaffolder: Scaffolder = {
      ...fakeScaffolder,
      async scaffold() {
        throw new ZitadelError("E_VALIDATION", "boom");
      },
    };
    const failingOrca = new Orca([fakeDetector], [failingScaffolder], [], LocalRuntime.DIR);

    await expect(failingOrca.scaffold(cwd, "fake")).rejects.toMatchObject({ code: "E_VALIDATION" });

    expect(await new Folder(dirname(cwd)).list(".")).toEqual([basename(cwd)]);
    expect(await new Folder(cwd).list(".")).toEqual([".zitadel"]);
  });

  it("refuses a non-empty directory without force", async ({ dir }) => {
    const cwd = await tmpPackageSafe(dir);
    await new Folder(cwd).writeText(".gitignore", "x\n");
    await expect(fakeOrca.scaffold(cwd, "fake")).rejects.toMatchObject({ code: "E_CONFLICT" });
  });

  it("throws E_CONFLICT when the directory already contains a project", async ({ dir }) => {
    const cwd = dir;
    await new Folder(cwd).writeText("package.json", "{}");
    await expect(fakeOrca.scaffold(cwd, "fake")).rejects.toMatchObject({ code: "E_CONFLICT" });
  });

  it("leaves a folder with an invalid package name as it was when the scaffolder fails in its subfolder", async ({
    dir,
  }) => {
    const parent = dir;
    const cwd = join(parent, "Tmp.W4SK1wDYDb");
    await Folder.create(cwd);
    class Failing extends AbstractCLIScaffolder {
      readonly displayName = "Failing";
      readonly supportedFrameworks = ["fake"];
      readonly nodeEngines: NodeEngines = {
        label: "failing-cli",
        spec: "failing-cli@1.0.0",
        fallback: ">=20",
        enforcement: "warn",
      };
      protected async create(createCwd: string): Promise<void> {
        await new Folder(createCwd).writeText("half-written.txt", "junk");
        throw new ZitadelError("E_VALIDATION", "boom");
      }
    }
    const failingOrca = new Orca([fakeDetector], [new Failing()], [], LocalRuntime.DIR);

    await expect(failingOrca.scaffold(cwd, "fake")).rejects.toMatchObject({ code: "E_VALIDATION" });
    expect(await new Folder(cwd).list(".")).toEqual([]);
  });

  it("leaves no directory behind when a scaffold into a new one fails", async ({ dir }) => {
    const parent = dir;
    const failingOrca = new Orca(
      [fakeDetector],
      [
        {
          ...fakeScaffolder,
          async scaffold(scaffoldCwd) {
            await new Folder(scaffoldCwd).writeText("half-written.txt", "junk");
            throw new ZitadelError("E_VALIDATION", "boom");
          },
        },
      ],
      [],
      LocalRuntime.DIR,
    );

    await expect(
      failingOrca.scaffold(join(parent, "shop", "my-zitadel-app"), "fake"),
    ).rejects.toMatchObject({ code: "E_VALIDATION" });
    await expect(new Folder(parent).list(".")).resolves.toEqual([]);
  });

  it("removes what a failed scaffold left in an empty directory", async ({ dir }) => {
    const cwd = await tmpPackageSafe(dir);
    const failingOrca = new Orca(
      [fakeDetector],
      [
        {
          ...fakeScaffolder,
          async scaffold(scaffoldCwd) {
            await new Folder(scaffoldCwd).writeText("half-written.txt", "junk");
            throw new ZitadelError("E_VALIDATION", "boom");
          },
        },
      ],
      [],
      LocalRuntime.DIR,
    );

    await expect(failingOrca.scaffold(cwd, "fake")).rejects.toMatchObject({
      code: "E_VALIDATION",
    });
    await expect(new Folder(cwd).list(".")).resolves.toEqual([]);
  });

  describe("undoably", () => {
    /** A scaffold that writes its own `.gitignore` and `package.json`, as the generators do. */
    const generatorOrca = new Orca(
      [fakeDetector],
      [
        {
          ...fakeScaffolder,
          async scaffold(scaffoldCwd) {
            await new Folder(scaffoldCwd).writeText(".gitignore", "node_modules\n");
            await new Folder(scaffoldCwd).writeText("package.json", "{}");
          },
        },
      ],
      [],
      LocalRuntime.DIR,
    );

    it("puts back what start left, without what was written after the scaffold", async ({
      dir,
    }) => {
      const cwd = await tmpPackageSafe(dir);
      await new Folder(cwd).writeText(".gitignore", ".zitadel/local/\n");
      await new Folder(cwd).mkdir(".zitadel/local");
      await new Folder(cwd).writeText(".zitadel/local/runtime.json", "{}");
      const scaffold = await generatorOrca.scaffoldUndoably(cwd, "fake");
      await new Folder(cwd).writeText("zitadel.json", "{}");
      await new Folder(cwd).writeText(".zitadel/secret", "{}");

      await scaffold.undo();

      await expect(new Folder(cwd).list(".")).resolves.toEqual([".gitignore", ".zitadel"]);
      await expect(new Folder(cwd).list(".zitadel")).resolves.toEqual(["local"]);
      await expect(new Folder(cwd).readIfExists(".gitignore")).resolves.toBe(".zitadel/local/\n");
      await expect(new Folder(cwd).readIfExists(".zitadel/local/runtime.json")).resolves.toBe("{}");
    });

    it("puts back the files the scaffold replaced with force", async ({ dir }) => {
      const cwd = await tmpPackageSafe(dir);
      await new Folder(cwd).writeText("package.json", "mine");
      await new Folder(cwd).writeText("notes.txt", "mine");
      const scaffold = await generatorOrca.scaffoldUndoably(cwd, "fake", true);

      await scaffold.undo();

      await expect(new Folder(cwd).list(".")).resolves.toEqual(["notes.txt", "package.json"]);
      await expect(new Folder(cwd).readIfExists("package.json")).resolves.toBe("mine");
    });

    it("puts back a directory that holds a link", async ({ dir }) => {
      const cwd = await tmpPackageSafe(dir);
      await new Folder(cwd).writeText("package.json", "mine");
      await symlink(join(dir, "missing"), join(cwd, ".env"));
      const scaffold = await generatorOrca.scaffoldUndoably(cwd, "fake", true);

      await scaffold.undo();

      await expect(new Folder(cwd).list(".")).resolves.toEqual([".env", "package.json"]);
      await expect(new Folder(cwd).readIfExists("package.json")).resolves.toBe("mine");
    });

    it("leaves nothing beside the directory once undone", async ({ dir }) => {
      const cwd = await tmpPackageSafe(dir);
      await new Folder(cwd).writeText("package.json", "mine");
      const scaffold = await generatorOrca.scaffoldUndoably(cwd, "fake", true);

      await scaffold.undo();

      await expect(new Folder(dirname(cwd)).list(".")).resolves.toEqual([basename(cwd)]);
    });

    it("keeps the new app, and nothing beside the directory, once kept", async ({ dir }) => {
      const cwd = await tmpPackageSafe(dir);
      await new Folder(cwd).writeText("package.json", "mine");
      const scaffold = await generatorOrca.scaffoldUndoably(cwd, "fake", true);

      await scaffold.keep();

      await expect(new Folder(cwd).readIfExists("package.json")).resolves.toBe("{}");
      await expect(new Folder(dirname(cwd)).list(".")).resolves.toEqual([basename(cwd)]);
    });

    it("creates a directory that does not exist yet", async ({ dir }) => {
      const cwd = join(dir, "shop", "my-zitadel-app");

      const scaffold = await generatorOrca.scaffoldUndoably(cwd, "fake");
      await scaffold.keep();

      await expect(new Folder(cwd).list(".")).resolves.toEqual([".gitignore", "package.json"]);
    });

    it("removes the directories it created once undone", async ({ dir }) => {
      const parent = dir;
      const scaffold = await generatorOrca.scaffoldUndoably(
        join(parent, "shop", "my-zitadel-app"),
        "fake",
      );

      await scaffold.undo();

      await expect(new Folder(parent).list(".")).resolves.toEqual([]);
    });

    it("undoes a scaffold whose app it cannot detect", async ({ dir }) => {
      const cwd = await tmpPackageSafe(dir);
      await new Folder(cwd).writeText(".gitignore", ".zitadel/local/\n");
      const undetectableOrca = new Orca(
        [fakeDetector],
        [
          {
            ...fakeScaffolder,
            async scaffold(scaffoldCwd) {
              await new Folder(scaffoldCwd).writeText("index.html", "<p>not an app</p>");
            },
          },
        ],
        [],
        LocalRuntime.DIR,
      );

      await expect(undetectableOrca.scaffoldUndoably(cwd, "fake")).rejects.toMatchObject({
        code: "E_FRAMEWORK_NOT_DETECTED",
      });
      await expect(new Folder(cwd).list(".")).resolves.toEqual([".gitignore"]);
    });
  });
});

describe("Orca.planScaffold", () => {
  it("describes the new app without touching the directory", async ({ dir }) => {
    const cwd = await tmpPackageSafe(dir);

    await expect(orca.planScaffold(cwd, "next")).resolves.toEqual({
      framework: "next",
      devPort: DEFAULT_DEV_PORT,
    });
    await expect(new Folder(cwd).list(".")).resolves.toEqual([]);
  });

  it("leaves a directory that does not exist yet uncreated", async ({ dir }) => {
    const cwd = join(dir, "my-zitadel-app");

    await orca.planScaffold(cwd, "next");

    expect(await new Folder(dirname(cwd)).stat(basename(cwd))).toBeUndefined();
  });

  it("offers the dev port a .env file in the directory declares", async ({ dir }) => {
    const cwd = await tmpPackageSafe(dir);
    await new Folder(cwd).writeText(".env.local", "PORT=4321\n");

    await expect(orca.planScaffold(cwd, "next")).resolves.toMatchObject({ devPort: 4321 });
  });

  it("plans a new app in a directory name npm does not accept", async ({ dir }) => {
    const cwd = join(dir, "Zitadel-Orca-Bad");
    await Folder.create(cwd);

    await expect(orca.planScaffold(cwd, "next")).resolves.toMatchObject({ framework: "next" });
  });

  it("refuses a framework it could create but not integrate", async ({ dir }) => {
    const cwd = await tmpPackageSafe(dir);
    const withoutPatchers = new Orca(detectors, scaffolders, [], LocalRuntime.DIR);

    await expect(withoutPatchers.planScaffold(cwd, "next")).rejects.toMatchObject({
      code: "E_VALIDATION",
      message: 'No patcher supports "next"',
    });
  });
});

describe("isDirectoryOrMissing", () => {
  it("accepts a directory", async ({ dir }) => {
    await expect(isDirectoryOrMissing(dir)).resolves.toBe(true);
  });

  it("accepts a path that does not exist yet", async ({ dir }) => {
    await expect(isDirectoryOrMissing(join(dir, "shop", "web"))).resolves.toBe(true);
  });

  it.for([
    ["a file", (file: string) => file],
    ["a path under a file", (file: string) => join(file, "web")],
    ["a path two levels under a file", (file: string) => join(file, "shop", "web")],
  ] as const)("does not accept %s", async ([_name, under], { dir }) => {
    const file = join(dir, "notes.txt");
    await new Folder(dirname(file)).writeText(basename(file), "");

    await expect(isDirectoryOrMissing(under(file))).resolves.toBe(false);
  });
});
