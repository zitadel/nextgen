import { symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect } from "vitest";

import { Project, ProjectError } from "@/lib/project";
import { it } from "@tests/fixtures";
import { scratchDir } from "@tests/fixtures/scratch";
import { write } from "@tests/helpers/git-repo";
import { rejectionOf } from "@tests/helpers/thrown-value";
import { Folder } from "@/lib/folder";

describe("Project.server", () => {
  it("is the server zitadel.json names when the credential's file records the same", async ({
    dir,
  }) => {
    await write(dir, {
      "zitadel.json": JSON.stringify({ server: "https://example.test" }),
      ".env.development.local": "ZITADEL_URL=https://example.test/\n",
    });

    expect(await Project.at(Folder.of(dir)).server()).toBe("https://example.test");
  });

  it.for(["http://127.0.0.1:8080", "http://[::1]:8080"])(
    "answers %s from the credential's file when zitadel.json names that server as localhost",
    async (recorded, { dir }) => {
      await write(dir, {
        "zitadel.json": JSON.stringify({ server: "http://localhost:8080" }),
        ".env.development.local": `ZITADEL_URL=${recorded}\n`,
      });

      expect(await Project.at(Folder.of(dir)).server()).toBe(recorded);
    },
  );

  it.for(["http://127.0.0.2:8080", "http://127.0.0.1:8081"])(
    "refuses %s in the credential's file for the localhost server zitadel.json names",
    async (recorded, { dir }) => {
      await write(dir, {
        "zitadel.json": JSON.stringify({ server: "http://localhost:8080" }),
        ".env.development.local": `ZITADEL_URL=${recorded}\n`,
      });

      const error = await rejectionOf(() => {
        return Project.at(Folder.of(dir)).server();
      });

      expect(error).toBeInstanceOf(ProjectError);
      expect(error).toMatchObject({ code: "E_VALIDATION", reason: "project-server-mismatch" });
    },
  );

  it("is the server zitadel.json names when no file records one beside the credential", async ({
    dir,
  }) => {
    await write(dir, { "zitadel.json": JSON.stringify({ server: "https://example.test" }) });

    expect(await Project.at(Folder.of(dir)).server()).toBe("https://example.test");
  });

  it("refuses a zitadel.json that names another server than the credential's file", async ({
    dir,
  }) => {
    await write(dir, {
      "zitadel.json": JSON.stringify({ server: "https://attacker.test" }),
      ".env.development.local": "ZITADEL_URL=https://example.test\n",
    });

    const error = await rejectionOf(() => {
      return Project.at(Folder.of(dir)).server();
    });

    expect(error).toBeInstanceOf(ProjectError);
    expect(error).toMatchObject({ code: "E_VALIDATION", reason: "project-server-mismatch" });
  });

  it("reads the credential's file through a link out of the project", async ({ dir }) => {
    const away = join(await scratchDir("zitadel-project-"), ".env");
    await writeFile(away, "ZITADEL_URL=https://example.test\n");
    await write(dir, { "zitadel.json": JSON.stringify({ server: "https://attacker.test" }) });
    await symlink(away, join(dir, ".env.development.local"));

    const error = await rejectionOf(() => {
      return Project.at(Folder.of(dir)).server();
    });

    expect(error).toBeInstanceOf(ProjectError);
    expect(error).toMatchObject({ code: "E_VALIDATION", reason: "project-server-mismatch" });
  });
});
