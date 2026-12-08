import { describe, expect } from "vitest";

import { Project } from "@/lib/project";
import { it } from "@tests/fixtures";
import { write } from "@tests/helpers/git-repo";
import { rejectionOf } from "@tests/helpers/thrown-value";

describe("Project.server", () => {
  it("is the server zitadel.json names when the credential's file records the same", async ({
    dir,
  }) => {
    await write(dir, {
      "zitadel.json": JSON.stringify({ server: "https://example.test" }),
      ".env.development.local": "ZITADEL_URL=https://example.test/\n",
    });

    expect(await Project.at(dir).server()).toBe("https://example.test");
  });

  it("is the server zitadel.json names when no file records one beside the credential", async ({
    dir,
  }) => {
    await write(dir, { "zitadel.json": JSON.stringify({ server: "https://example.test" }) });

    expect(await Project.at(dir).server()).toBe("https://example.test");
  });

  it("refuses a zitadel.json that names another server than the credential's file", async ({
    dir,
  }) => {
    await write(dir, {
      "zitadel.json": JSON.stringify({ server: "https://attacker.test" }),
      ".env.development.local": "ZITADEL_URL=https://example.test\n",
    });

    const error = await rejectionOf(() => {
      return Project.at(dir).server();
    });

    expect(error).toMatchObject({ code: "E_VALIDATION" });
  });
});
