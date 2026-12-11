import { mkdir, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect } from "vitest";

import { MetaSchemas, type ProjectMetaSchema } from "@/lib/meta-schemas";
import { SchemaState } from "@/lib/meta-schemas/schema-state";
import { Spelling } from "@/lib/suggestion";
import { it } from "@tests/fixtures";
import { Folder } from "@/lib/folder";

describe("SchemaState.maskVersion", () => {
  it("makes documents normalized for different CLI versions equal", () => {
    const body = { description: "Run `zitadel deploy` to publish.", items: ["`zitadel doctor`"] };

    expect(SchemaState.maskVersion(Spelling.at("1.2.0").normalizeJson(body))).toEqual(
      SchemaState.maskVersion(Spelling.at("1.3.0").normalizeJson(body)),
    );
  });

  it("keeps everything but the version", () => {
    expect(
      SchemaState.maskVersion({ a: "`npx @zitadel/cli@1.2.0 deploy` and @zitadel/sdk" }),
    ).toEqual({ a: "`npx @zitadel/cli@* deploy` and @zitadel/sdk" });
  });
});

/**
 * This CLI's meta-schema for branding.
 *
 * @returns The meta-schema.
 * @throws When this CLI ships none.
 */
function brandingMetaSchema(): ProjectMetaSchema {
  const file = MetaSchemas.of("0.1.0").files.find((candidate) => {
    return candidate.path === ".zitadel/meta/branding.json";
  });
  if (file === undefined) {
    throw new Error("no branding meta-schema");
  }
  return file;
}

describe("SchemaState.of", () => {
  it("takes a meta-schema at a link that points nowhere to be linked", async ({ dir }) => {
    await mkdir(join(dir, ".zitadel/meta"), { recursive: true });
    await symlink("../../src/page.tsx", join(dir, ".zitadel/meta/branding.json"));

    expect(await SchemaState.at(Folder.of(dir)).of(brandingMetaSchema())).toBe("linked");
  });

  it("takes a linked folder inside the project that holds the current meta-schema to be current", async ({
    dir,
  }) => {
    const file = brandingMetaSchema();
    await mkdir(join(dir, "shared/meta"), { recursive: true });
    await writeFile(join(dir, "shared/meta/branding.json"), file.contents);
    await mkdir(join(dir, ".zitadel"));
    await symlink("../shared/meta", join(dir, ".zitadel/meta"));

    expect(await SchemaState.at(Folder.of(dir)).of(file)).toBe("current");
  });

  it("takes a meta-schema at a link out of the project to be linked", async ({ dir, other }) => {
    const file = brandingMetaSchema();
    await writeFile(join(other, "branding.json"), file.contents);
    await mkdir(join(dir, ".zitadel/meta"), { recursive: true });
    await symlink(join(other, "branding.json"), join(dir, ".zitadel/meta/branding.json"));

    expect(await SchemaState.at(Folder.of(dir)).of(file)).toBe("linked");
  });
});
