import { describe, expect, it } from "vitest";

import { NamesACommit } from "@/lib/git/checks/names-a-commit";
import { fakeGit } from "@tests/helpers/git-repo";

describe("NamesACommit", () => {
  it.each([
    ["the commit it is at", "HEAD"],
    ["a branch", "main"],
    ["a remote branch", "origin/main"],
    ["an earlier commit", "HEAD~2"],
    ["an id", "a".repeat(40)],
  ])("passes for %s that git resolves", async (_, name) => {
    expect(await new NamesACommit(name).problem(fakeGit(() => ({})))).toBeNull();
  });

  it("asks git for the commit the name stands for, so a tag of one passes and a file does not", async () => {
    const calls: string[][] = [];
    const git = fakeGit((args) => {
      calls.push([...args]);
      return {};
    });

    await new NamesACommit("v1").problem(git);

    expect(calls).toEqual([["rev-parse", "--verify", "--quiet", "v1^{commit}"]]);
  });

  it.each([
    ["git does not know it", 1],
    ["git cannot parse it", 128],
  ])("fails for a name when %s", async (_, exitCode) => {
    expect(await new NamesACommit("mian").problem(fakeGit(() => ({ exitCode })))).toBe(
      "mian names no commit in this repository",
    );
  });

  it.each([
    ["an option", "--output=/tmp/x"],
    ["a short option", "-n"],
    ["nothing", ""],
  ])("fails for %s without asking git", async (_, name) => {
    const git = fakeGit(() => {
      throw new Error("git was asked");
    });

    expect(await new NamesACommit(name).problem(git)).toBe(`"${name}" is not the name of a commit`);
  });
});
