import { mkdir, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import type { ScaffoldPlan } from "@/lib/orca/patchers/rule/file-writer/types";
import { Folder } from "@/lib/folder";
import { reclaimableOps, withoutExistingTargets } from "@/lib/orca/patchers/rule/reclaim";
import { it as inAProject } from "@tests/fixtures";
import { ManagedFile } from "@/lib/orca/managed-file";

const plan: ScaffoldPlan = {
  ops: [
    { kind: "mkdir", path: ".zitadel" },
    { kind: "write", path: ".zitadel/secret", contents: "{}" },
    { kind: "write", path: "zitadel.json", contents: "{}" },
    { kind: "write", path: "app/login/page.tsx", contents: `${ManagedFile.MARKER}\nexport {}` },
    { kind: "append-gitignore", rules: [{ path: ".env", ignored: true, entry: ".env*" }] },
    { kind: "merge-env", path: ".env.local", entries: { A: "1" } },
    { kind: "add-dep", name: "pkg", version: "1.0.0" },
    { kind: "edit", path: "vite.config.ts", edit: (source) => source ?? "" },
  ],
  summary: [],
};

describe("reclaimableOps", () => {
  it("keeps env, gitignore, add-dep, edit, and marker-bearing writes", () => {
    const kinds = reclaimableOps(plan).map((op) => op.kind);
    expect(kinds).toEqual(["write", "append-gitignore", "merge-env", "add-dep", "edit"]);
  });

  it("replays an overwriting env merge as additive only", () => {
    const ops = reclaimableOps({
      ops: [
        { kind: "merge-env", path: ".env.development.local", entries: { A: "1" }, overwrite: true },
      ],
      summary: [],
    });
    expect(ops).toEqual([
      { kind: "merge-env", path: ".env.development.local", entries: { A: "1" }, overwrite: false },
    ]);
  });

  it("keeps config edits so doctor --fix can restore a removed proxy", () => {
    const ops = reclaimableOps(plan);
    expect(ops.some((op) => op.kind === "edit" && op.path === "vite.config.ts")).toBe(true);
  });

  it("keeps the managed page write but drops unmarked .zitadel/config writes", () => {
    const ops = reclaimableOps(plan);
    expect(ops.some((op) => op.kind === "write" && op.path === "app/login/page.tsx")).toBe(true);
    expect(ops.some((op) => op.kind === "write" && op.path === ".zitadel/secret")).toBe(false);
    expect(ops.some((op) => op.kind === "write" && op.path === "zitadel.json")).toBe(false);
    expect(ops.some((op) => op.kind === "mkdir")).toBe(false);
  });
});

describe("withoutExistingTargets", () => {
  inAProject.skipIf(process.platform === "win32")(
    "leaves out a write whose target sits below a link out of the project",
    async ({ dir, other }) => {
      await mkdir(join(other, "src"));
      await writeFile(join(other, "src", "App.tsx"), "export {};\n");
      await symlink(join(other, "src"), join(dir, "src"));

      const kept = await withoutExistingTargets(
        [
          { kind: "write", path: "src/App.tsx", contents: "new" },
          { kind: "write", path: "src/Other.tsx", contents: "new" },
        ],
        Folder.of(dir),
      );

      expect(kept).toEqual([{ kind: "write", path: "src/Other.tsx", contents: "new" }]);
    },
  );
});
