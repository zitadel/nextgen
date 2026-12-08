import { mkdir, symlink } from "node:fs/promises";
import { join } from "node:path";

import { describe, expect } from "vitest";

import { MetaSchemas, type ProjectMetaSchema } from "@/lib/meta-schemas";
import { SchemaState } from "@/lib/meta-schemas/schema-state";
import { Spelling } from "@/lib/suggestion";
import { it } from "@tests/fixtures";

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

    expect(await SchemaState.at(dir).of(brandingMetaSchema())).toBe("linked");
  });
});
