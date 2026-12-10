import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, describe, expect, it } from "vitest";

import { snapshotSchema } from "./checks.ts";

const dirs: string[] = [];

afterEach(() => {
  for (const dir of dirs.splice(0)) {
    rmSync(dir, { recursive: true, force: true });
  }
});

const SCHEMA = '{"type":"object"}';
const OUTSIDE = "outside the workspace";

/**
 * Lay out a workspace, a host-only snapshot folder and a file outside both.
 *
 * @returns The three paths, with the workspace's schemas folder not yet created.
 */
const layout = (): { workspace: string; snapshots: string; outside: string } => {
  const root = mkdtempSync(join(tmpdir(), "checks-"));
  dirs.push(root);
  const workspace = join(root, "work");
  const snapshots = join(root, "snapshots");
  const outside = join(root, "outside.json");
  mkdirSync(workspace);
  mkdirSync(snapshots);
  writeFileSync(outside, OUTSIDE);
  return { workspace, snapshots, outside };
};

describe("snapshotSchema", () => {
  it("copies the human-user schema into the snapshot folder", () => {
    const { workspace, snapshots } = layout();
    mkdirSync(join(workspace, ".zitadel/schemas"), { recursive: true });
    writeFileSync(join(workspace, ".zitadel/schemas/human-user.json"), SCHEMA);

    snapshotSchema(workspace, snapshots, 1);

    expect(readFileSync(join(snapshots, "after-stage1.json"), "utf8")).toBe(SCHEMA);
  });

  it("refuses a schema that links to a file outside the workspace", () => {
    const { workspace, snapshots, outside } = layout();
    mkdirSync(join(workspace, ".zitadel/schemas"), { recursive: true });
    symlinkSync(outside, join(workspace, ".zitadel/schemas/human-user.json"));

    expect(() => snapshotSchema(workspace, snapshots, 1)).toThrow();
    expect(existsSync(join(snapshots, "after-stage1.json"))).toBe(false);
    expect(readFileSync(outside, "utf8")).toBe(OUTSIDE);
  });

  it("refuses a schema under a schemas folder that links outside the workspace", () => {
    const { workspace, snapshots, outside } = layout();
    const elsewhere = join(outside, "..", "elsewhere");
    mkdirSync(elsewhere);
    writeFileSync(join(elsewhere, "human-user.json"), OUTSIDE);
    mkdirSync(join(workspace, ".zitadel"));
    symlinkSync(elsewhere, join(workspace, ".zitadel/schemas"));

    expect(() => snapshotSchema(workspace, snapshots, 1)).toThrow(/link or not a folder/);
    expect(existsSync(join(snapshots, "after-stage1.json"))).toBe(false);
  });

  it("refuses a schema that is not a regular file", () => {
    const { workspace, snapshots } = layout();
    mkdirSync(join(workspace, ".zitadel/schemas/human-user.json"), { recursive: true });

    expect(() => snapshotSchema(workspace, snapshots, 1)).toThrow(/not a regular file/);
    expect(existsSync(join(snapshots, "after-stage1.json"))).toBe(false);
  });

  it("refuses a snapshot path that links to a file outside and leaves that file unchanged", () => {
    const { workspace, snapshots, outside } = layout();
    mkdirSync(join(workspace, ".zitadel/schemas"), { recursive: true });
    writeFileSync(join(workspace, ".zitadel/schemas/human-user.json"), SCHEMA);
    symlinkSync(outside, join(snapshots, "after-stage1.json"));

    expect(() => snapshotSchema(workspace, snapshots, 1)).toThrow();
    expect(readFileSync(outside, "utf8")).toBe(OUTSIDE);
  });
});
