import { describe, expect, it } from "vitest";

import { NamesACommit } from "@/lib/git/checks/names-a-commit";
import { ExportAt } from "@/lib/git/operations/export-at";
import { fakeGit } from "@tests/helpers/git-repo";

const TREE = "b".repeat(40);

/** One call a {@link gitListing} was asked: its arguments, and whether it ran in a temporary staging area. */
interface Call {
  readonly args: readonly string[];
  readonly staged: boolean;
}

/** A git that answers `ls-tree` with `listed` and records each call in `calls`. */
function gitListing(listed: string, calls: Call[] = []) {
  return fakeGit((args, env) => {
    calls.push({ args: [...args], staged: env.GIT_INDEX_FILE !== undefined });
    if (args[0] === "ls-tree") {
      return { stdout: listed };
    }
    return {};
  });
}

describe("ExportAt", () => {
  it("is checked for the name being a commit", () => {
    expect(new ExportAt("main", ".zitadel", "/out", "").checks()).toStrictEqual([
      new NamesACommit("main"),
    ]);
  });

  it("writes nothing when refused, for the problem", () => {
    expect(new ExportAt("main", ".zitadel", "/out", "").refused("no such commit")).toEqual({
      exported: false,
      reason: "no such commit",
    });
  });

  it("asks the commit for the folder itself, named from the directory", async () => {
    const calls: Call[] = [];

    await new ExportAt("main", ".zitadel", "/out", "apps/web/").run(gitListing("", calls));

    expect(calls).toEqual([{ args: ["ls-tree", "-d", "main", "--", ".zitadel"], staged: false }]);
  });

  it.each([
    ["the commit has nothing there", ""],
    ["a submodule is there", `160000 commit ${TREE}\t.zitadel\n`],
  ])("writes nothing when %s", async (_, listed) => {
    expect(await new ExportAt("main", ".zitadel", "/out", "").run(gitListing(listed))).toEqual({
      exported: false,
      reason: "main has no folder .zitadel here",
    });
  });

  it("reads the folder's tree at its place in the repository and writes it out, in a temporary staging area", async () => {
    const calls: Call[] = [];
    const git = gitListing(`040000 tree ${TREE}\t.zitadel\n`, calls);

    await new ExportAt("main", ".zitadel", "/out", "apps/web/").run(git);

    expect(calls.slice(1)).toEqual([
      { args: ["read-tree", "--prefix=apps/web/.zitadel/", TREE], staged: true },
      { args: ["checkout-index", "--all", "--prefix=/out/"], staged: true },
    ]);
  });

  it.each([
    ["at the repository's root", "", "/out"],
    ["below it", "apps/web/", "/out/apps/web"],
  ])("names the folder that stands for a directory %s", async (_, prefix, dir) => {
    const git = gitListing(`040000 tree ${TREE}\t.zitadel\n`);

    expect(await new ExportAt("main", ".zitadel", "/out", prefix).run(git)).toEqual({
      exported: true,
      dir,
    });
  });
});
