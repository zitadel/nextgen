import { describe, expect, it } from "vitest";

import { BrokenFile, CONFIG_DIRECTORIES, ReleaseRetentionSettings } from "@/lib/zitadel";
import { MemoryStore } from "@tests/helpers/storage/backend/memory";
import { aFile, aReleaseRetentionSettings } from "@tests/helpers/config";

/**
 * The settings' file name under `.zitadel/releases/`.
 */
const NAME = "retention.json";

/**
 * The `$schema` pointer the settings file carries for an editor.
 */
const SCHEMA_REF = "../meta/release-retention-settings.json";

describe("ReleaseRetentionSettings.read", () => {
  it("takes settings the release retention contract takes as release retention settings", () => {
    const reading = ReleaseRetentionSettings.read(
      aFile("releaseRetention", NAME, aReleaseRetentionSettings()),
    );

    expect(reading).toBeInstanceOf(ReleaseRetentionSettings);
  });

  it.each([
    ["a keep above ten", { keep: 11 }],
    ["a negative keep", { keep: -1 }],
    ["a fractional keep", { keep: 1.5 }],
    ["an unknown key", { keep: 2, kepe: 1 }],
  ])("takes %s as a broken file, under contract/release-retention", (_case, body) => {
    const reading = ReleaseRetentionSettings.read(aFile("releaseRetention", NAME, body));

    expect(reading).toBeInstanceOf(BrokenFile);
    expect(reading).toMatchObject({ issues: [{ rule: "contract/release-retention" }] });
  });
});

describe("ReleaseRetentionSettings.keeping", () => {
  it("is keep at the one path, with the editor's $schema pointer, marked as created", () => {
    const settings = ReleaseRetentionSettings.keeping(2);

    expect(settings).toMatchObject({
      path: `${CONFIG_DIRECTORIES.releaseRetention}/${NAME}`,
      body: { $schema: SCHEMA_REF, keep: 2 },
      status: "created",
    });
  });
});

describe("ReleaseRetentionSettings.withKeep", () => {
  it("changes nothing when the file already states keep", () => {
    const settings = ReleaseRetentionSettings.of(
      aFile("releaseRetention", NAME, aReleaseRetentionSettings({ keep: 2 })),
    );

    const edit = settings.withKeep(2);

    expect(edit).toEqual({ document: settings, changed: false, skipped: [] });
  });

  it("writes keep 0 into a file that states none", () => {
    const settings = ReleaseRetentionSettings.of(
      aFile("releaseRetention", NAME, { $schema: SCHEMA_REF }),
    );

    const edit = settings.withKeep(0);

    expect(edit.changed).toBe(true);
  });

  it("sets keep, keeping the rest of the body", () => {
    const settings = ReleaseRetentionSettings.of(
      aFile("releaseRetention", NAME, { $schema: SCHEMA_REF, keep: 0 }),
    );

    const edit = settings.withKeep(3);

    expect(edit.changed).toBe(true);
    expect(edit.document).toMatchObject({
      body: { $schema: SCHEMA_REF, keep: 3 },
      status: "edited",
    });
  });
});

describe("ReleaseRetentionSettings.toWireBody", () => {
  it("drops the editor-only $schema pointer", () => {
    const settings = ReleaseRetentionSettings.of(
      aFile("releaseRetention", NAME, { $schema: SCHEMA_REF, keep: 2 }),
    );

    const body = settings.toWireBody(new MemoryStore());

    expect(body).toEqual({ keep: 2 });
  });
});
