import { existsSync } from "node:fs";
import { mkdir, readFile, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { afterEach, describe, expect, vi } from "vitest";

import { it } from "@tests/fixtures";
import { rejectionOf } from "@tests/helpers/thrown-value";

const rosie = vi.hoisted(() => ({ agents: vi.fn() }));

vi.mock("rosie-skills", () => rosie);

import { Skills } from "@/lib/skills";

const CLAUDE = { name: "claude", display: "Claude Code", detected: true, installPath: "/x" };

it.beforeEach(async ({ dir: packageRoot }) => {
  await mkdir(join(packageRoot, "dist/skills/zitadel-cli/references"), { recursive: true });
  await writeFile(join(packageRoot, "dist/skills/zitadel-cli/SKILL.md"), "this version\n");
  await mkdir(join(packageRoot, "dist/skills/zitadel"), { recursive: true });
  await writeFile(join(packageRoot, "dist/skills/zitadel/SKILL.md"), "router\n");
  rosie.agents.mockResolvedValue([{ ...CLAUDE, detected: false, installPath: null }]);
});

afterEach(() => {
  vi.clearAllMocks();
});

describe("Skills.bundled", () => {
  it("names the skills the package carries", async ({ dir: packageRoot }) => {
    expect(await Skills.bundled(packageRoot)).toEqual(["zitadel", "zitadel-cli"]);
  });

  it("refuses a package that carries no bundle", async ({ other: packageRoot }) => {
    const error = await rejectionOf(() => {
      return Skills.bundled(packageRoot);
    });

    expect(error).toMatchObject({
      message: expect.stringContaining("The skills bundle was not found"),
    });
  });
});

describe("Skills.dirs", () => {
  it("adds to the folder most agents read when Claude Code is nowhere", async ({
    other: project,
  }) => {
    expect(await Skills.dirs(project)).toEqual([".agents/skills"]);
  });

  it("adds to Claude Code's folder too when Claude Code is installed", async ({
    other: project,
  }) => {
    rosie.agents.mockResolvedValue([CLAUDE]);

    expect(await Skills.dirs(project)).toEqual([".agents/skills", ".claude/skills"]);
  });

  it("still adds to the folder most agents read when agent detection fails", async ({
    other: project,
  }) => {
    rosie.agents.mockRejectedValue(new Error("boom"));

    expect(await Skills.dirs(project)).toEqual([".agents/skills"]);
  });

  it("adds to Claude Code's folder too when the project has one", async ({ other: project }) => {
    await mkdir(join(project, ".claude"));

    expect(await Skills.dirs(project)).toEqual([".agents/skills", ".claude/skills"]);
  });

  it.skipIf(process.platform === "win32")(
    "adds to Claude Code's folder too when the project's is a link",
    async ({ dir: packageRoot, other: project }) => {
      await symlink(packageRoot, join(project, ".claude"));

      expect(await Skills.dirs(project)).toEqual([".agents/skills", ".claude/skills"]);
    },
  );
});

describe("Skills.add", () => {
  it("replaces an older version's copy, files it no longer has included", async ({
    dir: packageRoot,
    other: project,
  }) => {
    await mkdir(join(project, ".agents/skills/zitadel-cli"), { recursive: true });
    await writeFile(join(project, ".agents/skills/zitadel-cli/old.md"), "gone\n");

    await Skills.add({
      packageRoot,
      projectDir: project,
      skills: ["zitadel-cli"],
      dirs: [".agents/skills"],
    });

    expect(existsSync(join(project, ".agents/skills/zitadel-cli/old.md"))).toBe(false);
  });

  it("replaces a link to another copy without touching what it points at", async ({
    dir: packageRoot,
    other: project,
  }) => {
    const elsewhere = join(project, "elsewhere");
    await mkdir(elsewhere);
    await writeFile(join(elsewhere, "SKILL.md"), "someone else's\n");
    await mkdir(join(project, ".claude/skills"), { recursive: true });
    await symlink(elsewhere, join(project, ".claude/skills/zitadel-cli"));

    await Skills.add({
      packageRoot,
      projectDir: project,
      skills: ["zitadel-cli"],
      dirs: [".claude/skills"],
    });

    expect(await readFile(join(elsewhere, "SKILL.md"), "utf8")).toBe("someone else's\n");
  });

  it.skipIf(process.platform === "win32")(
    "adds through a .claude link that stays inside the project",
    async ({ dir: packageRoot, other: project }) => {
      await mkdir(join(project, "agent-config"));
      await symlink("agent-config", join(project, ".claude"));

      await Skills.add({
        packageRoot,
        projectDir: project,
        skills: ["zitadel-cli"],
        dirs: [".claude/skills"],
      });

      expect(
        await readFile(join(project, "agent-config/skills/zitadel-cli/SKILL.md"), "utf8"),
      ).toBe("this version\n");
    },
  );

  it.skipIf(process.platform === "win32")(
    "adds through an .agents link that leads out of the project, into the folder it names",
    async ({ dir: packageRoot, other: project }) => {
      const outside = join(packageRoot, "outside");
      await mkdir(outside);
      await symlink(outside, join(project, ".agents"));

      await Skills.add({
        packageRoot,
        projectDir: project,
        skills: ["zitadel-cli"],
        dirs: [".agents/skills"],
      });

      expect(await readFile(join(outside, "skills/zitadel-cli/SKILL.md"), "utf8")).toBe(
        "this version\n",
      );
    },
  );
});
