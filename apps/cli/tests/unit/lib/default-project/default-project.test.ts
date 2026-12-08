import { readFile, stat, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect } from "vitest";

import { it } from "@tests/fixtures";

import { DefaultProject } from "@/lib/default-project";

describe("DefaultProject", () => {
  it("keeps the project chosen, with its server's origin, readable only by its owner", async ({
    dir,
  }) => {
    const chosen = DefaultProject.required({ XDG_CONFIG_HOME: dir });

    await chosen.choose("https://example.com/some/path", "proj_1");

    await expect(chosen.read()).resolves.toMatchObject({
      server: "https://example.com",
      project_id: "proj_1",
    });
    expect(chosen.location).toBe(join(dir, "zitadel", "cli", "project.json"));
    if (process.platform !== "win32") {
      expect((await stat(chosen.location)).mode & 0o777).toBe(0o600);
    }
  });

  it("replaces an earlier choice", async ({ dir }) => {
    const chosen = DefaultProject.required({ XDG_CONFIG_HOME: dir });

    await chosen.choose("https://example.com", "proj_1");
    await chosen.choose("https://example.com", "proj_2");

    await expect(chosen.read()).resolves.toMatchObject({ project_id: "proj_2" });
  });

  it("forgets the choice, saying what it was", async ({ dir }) => {
    const chosen = DefaultProject.required({ XDG_CONFIG_HOME: dir });
    await chosen.choose("https://example.com", "proj_1");

    await expect(chosen.forget()).resolves.toMatchObject({ project_id: "proj_1" });
    await expect(chosen.read()).resolves.toBeUndefined();
    await expect(chosen.forget()).resolves.toBeUndefined();
  });

  it("reads no choice from a file it does not understand", async ({ dir }) => {
    const chosen = DefaultProject.required({ XDG_CONFIG_HOME: dir });
    await chosen.choose("https://example.com", "proj_1");
    await writeFile(chosen.location, "{not json");

    await expect(chosen.read()).resolves.toBeUndefined();
    expect(await readFile(chosen.location, "utf8")).toBe("{not json");
  });
});
