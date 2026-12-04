import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import { anApp, aSetUpApp } from "@tests/helpers/project";
import { cliVersion, expectedPublicCliCommand } from "@tests/helpers/run-cli";

const platform = usePlatformMock();

/**
 * The settings file the command writes.
 */
const RETENTION_FILE = ".zitadel/releases/retention.json";

/**
 * The editor schema the settings file's `$schema` points at.
 */
const RETENTION_META_SCHEMA = ".zitadel/meta/release-retention-settings.json";

/**
 * The headline of a run that set two earlier deployments.
 */
const KEEPING_TWO = `Set release retention to keep 2 earlier deployments in ${RETENTION_FILE}`;

/**
 * The headline of a run that found two earlier deployments already set.
 */
const ALREADY_KEEPING_TWO = "Release retention already keeps 2 earlier deployments";

/**
 * What to do once the setting is written.
 */
const NEXT_ACTIONS = [
  "See the diff with a dry run, then publish the setting with the next release.",
];

describe("settings release-retention", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("still writes the setting into the project", async () => {
        const app = await aSetUpApp();
        platform.isNotZitadel();

        const result = await app.setReleaseRetention(2);

        expect(result).toSucceed();
      });
    });

    describe("that is down", () => {
      it("still writes the setting into the project", async () => {
        const app = await aSetUpApp();
        platform.isUnavailable();

        const result = await app.setReleaseRetention(2);

        expect(result).toSucceed();
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await aSetUpApp();
      platform.servesAHostileOrigin();
      const args = ["settings", "release-retention", "--keep", "2"];

      await app.inEveryRendering((how) => app.run(how.json ? [...args, "--json"] : args, how.env));
    });

    describe("--json", () => {
      it("reports the file it wrote and what to do next", async () => {
        const app = await aSetUpApp();

        const result = await app.setReleaseRetention(2);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "settings:release-retention",
          source: "",
          status: "ok",
          data: {
            title: KEEPING_TWO,
            keep: 2,
            files_written: [RETENTION_FILE],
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
        await app.setReleaseRetention(2);

        const result = await app.setReleaseRetention(2);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "settings:release-retention",
          source: "",
          status: "skipped",
          reason: "already-set",
          data: { title: ALREADY_KEEPING_TWO, keep: 2 },
        });
      });

      it("changes a setting it wrote before", async () => {
        const app = await aSetUpApp();
        await app.setReleaseRetention(2);

        const result = await app.setReleaseRetention(0);

        expect(app.envelopeOf(result)).toMatchObject({
          status: "ok",
          data: {
            title: `Set release retention to keep no earlier deployment in ${RETENTION_FILE}`,
            files_written: [RETENTION_FILE],
          },
        });
      });

      it("writes a missing meta-schema when the setting is already there", async () => {
        const app = await aSetUpApp();
        await app.setReleaseRetention(2);
        await app.lacksEditorSchema("release-retention-settings");

        const result = await app.setReleaseRetention(2);

        expect(app.envelopeOf(result)).toMatchObject({
          status: "ok",
          data: { title: ALREADY_KEEPING_TWO, files_written: [RETENTION_META_SCHEMA] },
        });
      });

      it("leaves another file under .zitadel/releases/ alone, and writes retention.json", async () => {
        const app = await aSetUpApp();
        const other = await app.writeReleasesFile("settings.json", { keep: 1 });
        const before = await app.snapshot();

        const result = await app.setReleaseRetention(2);

        expect(app.envelopeOf(result)).toMatchObject({
          status: "ok",
          data: {
            title: KEEPING_TWO,
            files_written: [RETENTION_FILE],
          },
        });
        expect(await before.changes()).toMatchObject({ added: [RETENTION_FILE], modified: [] });
        expect(await app.readProjectFile(other)).toBe(`${JSON.stringify({ keep: 1 }, null, 2)}\n`);
      });

      it("refuses a keep the release retention settings do not take", async () => {
        const app = await aSetUpApp();

        const result = await app.setReleaseRetention(11);

        expect(app.envelopeOf(result)).toMatchObject({ status: "error", code: "E_VALIDATION" });
      });
    });

    describe("on a dry run", () => {
      it("reports the file it would write, with the real command to run next", async () => {
        const app = await aSetUpApp();

        const result = await app.setReleaseRetention(2, ["--dry-run"]);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "settings:release-retention",
          source: "",
          status: "ok",
          data: {
            dry_run: true,
            title: `Would set release retention to keep 2 earlier deployments in ${RETENTION_FILE} (dry run)`,
            verb: "set",
            topic: "release-retention",
            keep: 2,
            files_would_write: [RETENTION_FILE],
            next_commands: [
              expectedPublicCliCommand(`settings release-retention --keep 2 --cwd ${app.path}`),
            ],
          },
          warnings: [],
        });
      });

      it("writes nothing", async () => {
        const app = await aSetUpApp();
        const before = await app.snapshot();

        await app.setReleaseRetention(2, ["--dry-run"]);

        expect(await before.changes()).toMatchObject({ added: [], modified: [], removed: [] });
      });

      it("answers ok when the setting is already there", async () => {
        const app = await aSetUpApp();
        await app.setReleaseRetention(2);

        const result = await app.setReleaseRetention(2, ["--dry-run"]);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "settings:release-retention",
          source: "",
          status: "ok",
          data: { title: `${ALREADY_KEEPING_TWO} (dry run)`, dry_run: true, keep: 2 },
          warnings: [],
        });
      });
    });

    describe("with a settings file the release retention contract refuses", () => {
      it("is refused and writes nothing, as deploy would refuse it", async () => {
        const app = await aSetUpApp();
        await app.writeReleasesFile("retention.json", { keep: 99 });
        const before = await app.snapshot();

        const result = await app.setReleaseRetention(2);

        expect(app.envelopeOf(result)).toMatchObject({ status: "error", code: "E_VALIDATION" });
        expect(await before.changes()).toMatchObject({ added: [], modified: [], removed: [] });
      });
    });

    describe("in a directory setup has not made a project", () => {
      it("is refused, with setup as the way out", async () => {
        const app = await anApp();

        const result = await app.setReleaseRetention(2);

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

        const result = await app.run(["settings", "release-retention", "--keep", "2"]);

        expect(result.stdout.split("\n")[0]).toBe(KEEPING_TWO);
      });

      it("says to deploy once the setting is written", async () => {
        const app = await aSetUpApp();

        const result = await app.run(["settings", "release-retention", "--keep", "2"]);

        expect(result).toSayOnce(expectedPublicCliCommand(`deploy --dry-run --cwd ${app.path}`));
      });

      it("heads a second run with the headline the envelope carries", async () => {
        const app = await aSetUpApp();
        await app.setReleaseRetention(2);

        const result = await app.run(["settings", "release-retention", "--keep", "2"]);

        expect(result.stdout.split("\n")[0]).toBe(ALREADY_KEEPING_TWO);
      });
    });
  });
});
