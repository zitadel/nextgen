import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import { anApp, aSetUpApp } from "@tests/helpers/project";
import { cliVersion, expectedPublicCliCommand } from "@tests/helpers/run-cli";

const platform = usePlatformMock();

/**
 * The settings file the command writes.
 */
const PINNING_FILE = ".zitadel/pinning/pinning.json";

/**
 * The editor schema the settings file's `$schema` points at.
 */
const PINNING_META_SCHEMA = ".zitadel/meta/pinning-settings.json";

/**
 * The headline of a run that set two earlier deployments.
 */
const KEEPING_TWO = `Set pinning to keep 2 earlier deployments in ${PINNING_FILE}`;

/**
 * The headline of a run that found two earlier deployments already set.
 */
const ALREADY_KEEPING_TWO = "Pinning already keeps 2 earlier deployments";

/**
 * What to do once the setting is written.
 */
const NEXT_ACTIONS = [
  "See the diff with a dry run, then publish the setting with the next release.",
];

describe("settings pinning", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("still writes the setting into the project", async () => {
        const app = await aSetUpApp();
        platform.isNotZitadel();

        const result = await app.setPinning(2);

        expect(result).toSucceed();
      });
    });

    describe("that is down", () => {
      it("still writes the setting into the project", async () => {
        const app = await aSetUpApp();
        platform.isUnavailable();

        const result = await app.setPinning(2);

        expect(result).toSucceed();
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await aSetUpApp();
      platform.servesAHostileOrigin();
      const args = ["settings", "pinning", "--keep", "2"];

      await app.inEveryRendering((how) => app.run(how.json ? [...args, "--json"] : args, how.env));
    });

    describe("--json", () => {
      it("reports the file it wrote and what to do next", async () => {
        const app = await aSetUpApp();

        const result = await app.setPinning(2);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "settings:pinning",
          source: "",
          status: "ok",
          data: {
            title: KEEPING_TWO,
            keep: 2,
            files_written: [PINNING_FILE],
            next_actions: NEXT_ACTIONS,
            next_commands: [
              expectedPublicCliCommand(`deploy --dry-run --cwd ${app.path}`),
              expectedPublicCliCommand(`deploy --message '<what changed>' --cwd ${app.path}`),
            ],
          },
          warnings: [],
        });
      });

      it("reports nothing to do the second time", async () => {
        const app = await aSetUpApp();
        await app.setPinning(2);

        const result = await app.setPinning(2);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "settings:pinning",
          source: "",
          status: "skipped",
          reason: "already-set",
          data: { title: ALREADY_KEEPING_TWO, keep: 2 },
        });
      });

      it("changes a setting it wrote before", async () => {
        const app = await aSetUpApp();
        await app.setPinning(2);

        const result = await app.setPinning(0);

        expect(app.envelopeOf(result)).toMatchObject({
          status: "ok",
          data: {
            title: `Set pinning to keep no earlier deployment in ${PINNING_FILE}`,
            files_written: [PINNING_FILE],
          },
        });
      });

      it("writes a missing meta-schema when the setting is already there", async () => {
        const app = await aSetUpApp();
        await app.setPinning(2);
        await app.lacksEditorSchema("pinning-settings");

        const result = await app.setPinning(2);

        expect(app.envelopeOf(result)).toMatchObject({
          status: "ok",
          data: { title: ALREADY_KEEPING_TWO, files_written: [PINNING_META_SCHEMA] },
        });
      });

      it("sets the settings the project already has in place, whatever their name", async () => {
        const app = await aSetUpApp();
        const file = await app.writePinningSettings("settings.json", { keep: 1 });

        const result = await app.setPinning(2);

        expect(app.envelopeOf(result)).toMatchObject({
          status: "ok",
          data: {
            title: `Set pinning to keep 2 earlier deployments in ${file}`,
            files_written: [file],
          },
        });
      });

      it("refuses a keep the pinning settings do not take", async () => {
        const app = await aSetUpApp();

        const result = await app.setPinning(11);

        expect(app.envelopeOf(result)).toMatchObject({ status: "error", code: "E_VALIDATION" });
      });
    });

    describe("on a dry run", () => {
      it("reports the file it would write, with the real command to run next", async () => {
        const app = await aSetUpApp();

        const result = await app.setPinning(2, ["--dry-run"]);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "settings:pinning",
          source: "",
          status: "ok",
          data: {
            dry_run: true,
            title: `Would set pinning to keep 2 earlier deployments in ${PINNING_FILE} (dry run)`,
            verb: "set",
            topic: "pinning",
            keep: 2,
            files_would_write: [PINNING_FILE],
            next_commands: [
              expectedPublicCliCommand(`settings pinning --keep 2 --cwd ${app.path}`),
            ],
          },
          warnings: [],
        });
      });

      it("writes nothing", async () => {
        const app = await aSetUpApp();
        const before = await app.snapshot();

        await app.setPinning(2, ["--dry-run"]);

        expect(await before.changes()).toMatchObject({ added: [], modified: [], removed: [] });
      });

      it("answers ok when the setting is already there", async () => {
        const app = await aSetUpApp();
        await app.setPinning(2);

        const result = await app.setPinning(2, ["--dry-run"]);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "settings:pinning",
          source: "",
          status: "ok",
          data: { title: `${ALREADY_KEEPING_TWO} (dry run)`, dry_run: true, keep: 2 },
          warnings: [],
        });
      });
    });

    describe("with two settings files under .zitadel/pinning/", () => {
      it("is refused and writes nothing, as deploy would refuse them", async () => {
        const app = await aSetUpApp();
        await app.writePinningSettings("a.json", { keep: 1 });
        await app.writePinningSettings("b.json", { keep: 2 });
        const before = await app.snapshot();

        const result = await app.setPinning(3);

        expect(app.envelopeOf(result)).toMatchObject({ status: "error", code: "E_VALIDATION" });
        expect(await before.changes()).toMatchObject({ added: [], modified: [], removed: [] });
      });
    });

    describe("with a settings file the pinning contract refuses", () => {
      it("is refused and writes nothing, as deploy would refuse it", async () => {
        const app = await aSetUpApp();
        await app.writePinningSettings("pinning.json", { keep: 99 });
        const before = await app.snapshot();

        const result = await app.setPinning(2);

        expect(app.envelopeOf(result)).toMatchObject({ status: "error", code: "E_VALIDATION" });
        expect(await before.changes()).toMatchObject({ added: [], modified: [], removed: [] });
      });
    });

    describe("in a directory setup has not made a project", () => {
      it("is refused, with setup as the way out", async () => {
        const app = await anApp();

        const result = await app.setPinning(2);

        expect(app.envelopeOf(result)).toMatchObject({
          status: "error",
          code: "E_VALIDATION",
          next_commands: [expectedPublicCliCommand(`setup --cwd ${app.path}`)],
        });
      });
    });

    describe("rendered for a terminal", () => {
      it("heads the text with the headline the envelope carries", async () => {
        const app = await aSetUpApp();

        const result = await app.run(["settings", "pinning", "--keep", "2"]);

        expect(result.stdout.split("\n")[0]).toBe(KEEPING_TWO);
      });

      it("says to deploy once the setting is written", async () => {
        const app = await aSetUpApp();

        const result = await app.run(["settings", "pinning", "--keep", "2"]);

        expect(result).toSayOnce(expectedPublicCliCommand(`deploy --dry-run --cwd ${app.path}`));
      });

      it("heads a second run with the headline the envelope carries", async () => {
        const app = await aSetUpApp();
        await app.setPinning(2);

        const result = await app.run(["settings", "pinning", "--keep", "2"]);

        expect(result.stdout.split("\n")[0]).toBe(ALREADY_KEEPING_TWO);
      });
    });
  });
});
