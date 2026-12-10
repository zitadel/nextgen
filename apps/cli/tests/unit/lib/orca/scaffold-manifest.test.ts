import { mkdir, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect } from "vitest";

import { Orca } from "@/lib/orca";
import { ManagedFile } from "@/lib/orca/managed-file";
import { it } from "@tests/fixtures";
import { Folder } from "@/lib/folder";

describe("Orca.scaffoldHash", () => {
  it("hashes the raw text, so the same bytes give the same hash", () => {
    expect(Orca.scaffoldHash("a\n")).toBe(Orca.scaffoldHash("a\n"));
    expect(Orca.scaffoldHash("a\n")).not.toBe(Orca.scaffoldHash("a"));
  });
});

describe("Orca.readManifest", () => {
  it("is undefined when the project has no state", async ({ dir }) => {
    expect(await Orca.readManifest(Folder.of(dir))).toBeUndefined();
  });

  it("reads the files setup recorded", async ({ dir }) => {
    await mkdir(join(dir, ".zitadel"), { recursive: true });
    await writeFile(
      join(dir, ".zitadel/state.json"),
      JSON.stringify({
        scaffold: { files: { "app/page.tsx": { hash: "abc", class: "presentation" } } },
      }),
    );

    expect((await Orca.readManifest(Folder.of(dir)))?.files).toEqual({
      "app/page.tsx": { hash: "abc", class: "presentation" },
    });
  });

  const MALFORMED = [
    ["an array of files", { scaffold: { files: [] } }],
    ["an entry without a hash", { scaffold: { files: { a: { class: "presentation" } } } }],
    ["an unknown class", { scaffold: { files: { a: { hash: "x", class: "other" } } } }],
    ["an unknown posture", { scaffold: { files: {}, posture: "frame" } }],
    [
      "a file outside the project",
      { scaffold: { files: { "../../../dev/zero": { hash: "x", class: "presentation" } } } },
    ],
    [
      "a file named by its absolute path",
      { scaffold: { files: { "/dev/zero": { hash: "x", class: "presentation" } } } },
    ],
    [
      "a file climbing out with a Windows separator",
      { scaffold: { files: { "app\\..\\..\\secret": { hash: "x", class: "presentation" } } } },
    ],
  ] as const;

  for (const [what, state] of MALFORMED) {
    it(`degrades to undefined for ${what}`, async ({ dir }) => {
      await mkdir(join(dir, ".zitadel"), { recursive: true });
      await writeFile(join(dir, ".zitadel/state.json"), JSON.stringify(state));

      expect(await Orca.readManifest(Folder.of(dir))).toBeUndefined();
    });
  }
});

describe("Orca.writeManifest", () => {
  const ACTIONS = {
    markedFiles: ["app/app.vue", "app/pages/login.vue"],
    rootConfigFiles: [],
    directories: [],
    envBackups: [],
    dependencies: [],
    configEdits: [],
    guidanceFiles: [],
  };

  it("records the touched files that carry the managed-file marker", async ({ dir }) => {
    await mkdir(join(dir, "app/pages"), { recursive: true });
    await mkdir(join(dir, ".zitadel"), { recursive: true });
    await writeFile(join(dir, ".zitadel/state.json"), "{}");
    await writeFile(join(dir, "app/pages/login.vue"), `<!-- ${ManagedFile.MARKER} -->\n`);

    await Orca.writeManifest({
      folder: Folder.of(dir),
      actions: ACTIONS,
      written: ["app/pages/login.vue"],
    });

    expect(Object.keys((await Orca.readManifest(Folder.of(dir)))?.files ?? {})).toEqual([
      "app/pages/login.vue",
    ]);
  });

  it("leaves out a touched file that kept the user's own content", async ({ dir }) => {
    await mkdir(join(dir, "app"), { recursive: true });
    await mkdir(join(dir, ".zitadel"), { recursive: true });
    await writeFile(join(dir, ".zitadel/state.json"), "{}");
    await writeFile(join(dir, "app/app.vue"), "<template><NuxtPage /></template>\n");

    await Orca.writeManifest({
      folder: Folder.of(dir),
      actions: ACTIONS,
      written: ["app/app.vue"],
    });

    expect((await Orca.readManifest(Folder.of(dir)))?.files).toEqual({});
  });
});
