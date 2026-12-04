import { describe, expect, it } from "vitest";

import { BrokenFile, CONFIG_DIRECTORIES, PinningSettings } from "@/lib/zitadel";
import { MemoryStore } from "@tests/helpers/storage/backend/memory";
import { aFile, aPinningSettings } from "@tests/helpers/config";

/**
 * The settings' file name under `.zitadel/releases/`.
 */
const NAME = "pinning.json";

/**
 * The `$schema` pointer the settings file carries for an editor.
 */
const SCHEMA_REF = "../meta/pinning-settings.json";

describe("PinningSettings.read", () => {
  it("takes settings the pinning contract takes as pinning settings", () => {
    const reading = PinningSettings.read(aFile("pinning", NAME, aPinningSettings()));

    expect(reading).toBeInstanceOf(PinningSettings);
  });

  it.each([
    ["a keep above ten", { keep: 11 }],
    ["a negative keep", { keep: -1 }],
    ["a fractional keep", { keep: 1.5 }],
    ["an unknown key", { keep: 2, kepe: 1 }],
  ])("takes %s as a broken file, under contract/pinning", (_case, body) => {
    const reading = PinningSettings.read(aFile("pinning", NAME, body));

    expect(reading).toBeInstanceOf(BrokenFile);
    expect(reading).toMatchObject({ issues: [{ rule: "contract/pinning" }] });
  });
});

describe("PinningSettings.keeping", () => {
  it("is keep at the one path, with the editor's $schema pointer, marked as created", () => {
    const settings = PinningSettings.keeping(2);

    expect(settings).toMatchObject({
      path: `${CONFIG_DIRECTORIES.pinning}/${NAME}`,
      body: { $schema: SCHEMA_REF, keep: 2 },
      status: "created",
    });
  });
});

describe("PinningSettings.withKeep", () => {
  it("changes nothing when the file already states keep", () => {
    const settings = PinningSettings.of(aFile("pinning", NAME, aPinningSettings({ keep: 2 })));

    const edit = settings.withKeep(2);

    expect(edit).toEqual({ document: settings, changed: false, skipped: [] });
  });

  it("writes keep 0 into a file that states none", () => {
    const settings = PinningSettings.of(aFile("pinning", NAME, { $schema: SCHEMA_REF }));

    const edit = settings.withKeep(0);

    expect(edit.changed).toBe(true);
  });

  it("sets keep, keeping the rest of the body", () => {
    const settings = PinningSettings.of(aFile("pinning", NAME, { $schema: SCHEMA_REF, keep: 0 }));

    const edit = settings.withKeep(3);

    expect(edit.changed).toBe(true);
    expect(edit.document).toMatchObject({
      body: { $schema: SCHEMA_REF, keep: 3 },
      status: "edited",
    });
  });
});

describe("PinningSettings.toWireBody", () => {
  it("drops the editor-only $schema pointer", () => {
    const settings = PinningSettings.of(aFile("pinning", NAME, { $schema: SCHEMA_REF, keep: 2 }));

    const body = settings.toWireBody(new MemoryStore());

    expect(body).toEqual({ keep: 2 });
  });
});
