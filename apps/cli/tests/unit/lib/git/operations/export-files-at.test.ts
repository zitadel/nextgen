import { describe, expect, it } from "vitest";

import { NamesACommit } from "@/lib/git/checks/names-a-commit";
import { ExportFilesAt } from "@/lib/git/operations/export-files-at";
import { fakeGit } from "@tests/helpers/git-repo";

/** One call a {@link recordingGit} saw: its arguments, and whether it ran in a temporary staging area. */
interface Call {
  readonly args: readonly string[];
  readonly staged: boolean;
}

/** A git that records every call in `calls`. */
function recordingGit(calls: Call[] = [], checkoutExitCode = 0) {
  return fakeGit((args, env) => {
    calls.push({ args: [...args], staged: env.GIT_INDEX_FILE !== undefined });
    if (args[0] === "checkout-index") {
      return { exitCode: checkoutExitCode };
    }
    return {};
  });
}

describe("ExportFilesAt", () => {
  it("is checked for the name being a commit", () => {
    expect(new ExportFilesAt("main", ["templates/login.liquid"], "/out").checks()).toStrictEqual([
      new NamesACommit("main"),
    ]);
  });

  it("answers false when refused", () => {
    expect(new ExportFilesAt("main", ["templates/login.liquid"], "/out").refused()).toBe(false);
  });

  it("starts no git process when no paths are asked for", async () => {
    const calls: Call[] = [];

    const exported = await new ExportFilesAt("main", [], "/out").run(recordingGit(calls));

    expect(exported).toBe(true);
    expect(calls).toEqual([]);
  });

  it("reads the commit into a temporary staging area and checks out literal paths under the folder", async () => {
    const calls: Call[] = [];

    const exported = await new ExportFilesAt("main", ["templates/login.liquid"], "/out").run(
      recordingGit(calls),
    );

    expect(exported).toBe(true);
    expect(calls).toEqual([
      { args: ["read-tree", "main"], staged: true },
      {
        args: [
          "checkout-index",
          "--quiet",
          "--prefix=/out/",
          "--",
          ":(literal)templates/login.liquid",
        ],
        staged: true,
      },
    ]);
  });

  it("ignores an exit code 1 from checkout-index when a file is absent from the commit", async () => {
    const exported = await new ExportFilesAt("main", ["missing.liquid"], "/out").run(
      recordingGit([], 1),
    );

    expect(exported).toBe(true);
  });
});
