import { describe, expect, it } from "vitest";

import { usePlatformMock } from "@tests/helpers/platform";
import {
  aFreshCheckoutHoldingARefusedSchemaOf,
  aFreshCheckoutOf,
  anUndeployedEnvironment,
  aSetUpApp,
  MOCK_SERVER_URL,
} from "@tests/helpers/project";
import { cliVersion, expectedPublicCliCommand, pressCtrlC } from "@tests/helpers/run-cli";

const platform = usePlatformMock();

const PINNED = [
  {
    kind: "flow_definition",
    handle: "default-login",
    path: ".zitadel/flows/default-login.json",
  },
  {
    kind: "schema",
    handle: "human-user",
    path: ".zitadel/schemas/human-user.json",
  },
];

const SKIPPED = [
  { kind: "policy", handle: "password" },
  { kind: "policy", handle: "sign_up" },
];

const SKIPPED_WARNINGS = [
  'The project serves policy "password", which pull cannot rebuild locally yet; reconcile it by hand.',
  'The project serves policy "sign_up", which pull cannot rebuild locally yet; reconcile it by hand.',
];

/** A revision as pull names it in a title: its algorithm and 12 digits. */
function short(revision: string | undefined): string {
  return (revision ?? "").slice(0, "sha256:".length + 12);
}

describe("pull", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("fails", async () => {
        const app = await aSetUpApp();
        platform.isNotZitadel();

        const result = await app.run(["pull", "--json"]);

        expect(app.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: cliVersion.version,
          command: "pull",
          source: MOCK_SERVER_URL,
          code: "E_NOT_FOUND",
          message: expect.stringMatching(
            /^GET http:\/\/mock\.zitadel\.test\/api\/v1\/projects\/proj-[0-9a-f]+\/configuration returned 404/,
          ),
          details: {
            status: 404,
            url: expect.stringMatching(/\/api\/v1\/projects\/proj-[0-9a-f]+\/configuration$/),
            body: { raw: "<html>not here</html>" },
          },
        });
      });
    });

    describe("that is down", () => {
      it("fails", async () => {
        const app = await aSetUpApp();
        platform.isUnavailable();

        const result = await app.run(["pull", "--json"]);

        expect(app.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: cliVersion.version,
          command: "pull",
          source: MOCK_SERVER_URL,
          code: "E_NETWORK",
          message: "down",
          details: {
            status: 503,
            url: expect.stringMatching(/\/api\/v1\/projects\/proj-[0-9a-f]+\/configuration$/),
            body: { code: "unavailable", message: "down" },
          },
        });
      });
    });

    describe("that hangs", () => {
      it("stops on Ctrl-C", async () => {
        const app = await aSetUpApp();
        const waiting = platform.hangs();

        const result = app.run(["pull", "--json"]);
        await waiting;
        pressCtrlC();

        expect(app.envelopeOf(await result)).toEqual({
          status: "error",
          cli_version: cliVersion.version,
          command: "pull",
          source: MOCK_SERVER_URL,
          code: "E_CANCELLED",
          message: "Cancelled",
          hint: "The command was cancelled with Ctrl-C.",
        });
      });

      it("exits 130", async () => {
        const app = await aSetUpApp();
        const waiting = platform.hangs();

        const result = app.run(["pull", "--json"]);
        await waiting;
        pressCtrlC();

        expect(await result).toExitWith(130);
      });
    });
  });

  describe("against a valid server", () => {
    it("holds its invariants in every rendering", async () => {
      const app = await aSetUpApp();
      await app.addPrimaryOrigin();
      await app.setVariable("HOST", "app.acme.com");
      await app.deployData();
      platform.servesAHostileOrigin();
      const args = ["pull"];

      await app.inEveryRendering((how) => {
        return app.run(how.json ? [...args, "--json"] : args, how.env);
      });
    });

    describe("--json", () => {
      it("rebuilds the live configuration into a fresh checkout", async () => {
        const project = await aSetUpApp();
        const deployed = await project.deployData();
        const checkout = await aFreshCheckoutOf(project);

        const result = await checkout.run(["pull", "--json"]);

        expect(checkout.envelopeOf(result)).toEqual({
          status: "ok",
          cli_version: cliVersion.version,
          command: "pull",
          source: MOCK_SERVER_URL,
          data: {
            title: `Pulled 2 files from ${short(deployed.revision)}`,
            revision: deployed.revision,
            pulled: PINNED,
            skipped: SKIPPED,
            next_commands: [
              expectedPublicCliCommand(checkout.againAsRun("deploy --message '<what changed>'")),
            ],
          },
          warnings: SKIPPED_WARNINGS,
        });
      });

      it("rebuilds a .zitadel the fresh checkout can deploy back", async () => {
        const project = await aSetUpApp();
        await project.deployData();
        const checkout = await aFreshCheckoutOf(project);

        await checkout.run(["pull", "--json"]);

        expect(await checkout.deploy()).toSucceed();
      });

      it("succeeds over a local schema its contract refuses", async () => {
        const project = await aSetUpApp();
        const deployed = await project.deployData();
        const checkout = await aFreshCheckoutHoldingARefusedSchemaOf(project);

        const result = await checkout.run(["pull", "--json"]);

        expect(checkout.envelopeOf(result)).toEqual({
          status: "ok",
          cli_version: cliVersion.version,
          command: "pull",
          source: MOCK_SERVER_URL,
          data: {
            title: `Pulled 2 files from ${short(deployed.revision)}`,
            revision: deployed.revision,
            pulled: [
              PINNED[0],
              {
                kind: "schema",
                handle: "human-user",
                path: ".zitadel/schemas/default-human-user.json",
              },
            ],
            skipped: SKIPPED,
            next_commands: [
              expectedPublicCliCommand(checkout.againAsRun("deploy --message '<what changed>'")),
            ],
          },
          warnings: SKIPPED_WARNINGS,
        });
      });

      it("replaces a local schema its contract refuses so the checkout deploys", async () => {
        const project = await aSetUpApp();
        await project.deployData();
        const checkout = await aFreshCheckoutHoldingARefusedSchemaOf(project);

        await checkout.run(["pull", "--json"]);

        expect(await checkout.deploy()).toSucceed();
      });

      it("pulls with a credential that may not read variables", async () => {
        const project = await aSetUpApp();
        const deployed = await project.deployData();
        const checkout = await aFreshCheckoutOf(project);
        platform.refusesVariableReads();

        const result = await checkout.run(["pull", "--json"]);

        expect(checkout.envelopeOf(result)).toEqual({
          status: "ok",
          cli_version: cliVersion.version,
          command: "pull",
          source: MOCK_SERVER_URL,
          data: {
            title: `Pulled 2 files from ${short(deployed.revision)}`,
            revision: deployed.revision,
            pulled: PINNED,
            skipped: SKIPPED,
            next_commands: [
              expectedPublicCliCommand(checkout.againAsRun("deploy --message '<what changed>'")),
            ],
          },
          warnings: SKIPPED_WARNINGS,
        });
      });

      it("fails when nothing is deployed to pull", async () => {
        const project = await anUndeployedEnvironment();

        const result = await project.run(["pull", "--env", "staging", "--json"]);

        expect(project.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: cliVersion.version,
          command: "pull",
          source: MOCK_SERVER_URL,
          code: "E_NOT_FOUND",
          message: "Nothing is deployed to the project yet",
          hint: `Deploy first with ${expectedPublicCliCommand(`deploy --message '<what changed>' --env staging --server ${MOCK_SERVER_URL} --cwd ${project.path}`)}, then pull.`,
        });
      });

      describe("under --dry-run", () => {
        it("lists what it would write", async () => {
          const project = await aSetUpApp();
          const deployed = await project.deployData();
          const checkout = await aFreshCheckoutOf(project);

          const result = await checkout.run(["pull", "--dry-run", "--json"]);

          expect(checkout.envelopeOf(result)).toEqual({
            status: "ok",
            cli_version: cliVersion.version,
            command: "pull",
            source: MOCK_SERVER_URL,
            data: {
              title: `Would write 2 files from ${short(deployed.revision)} (dry run)`,
              revision: deployed.revision,
              pulled: PINNED,
              skipped: SKIPPED,
              dry_run: true,
              verb: "write",
              topic: "pull",
              next_commands: [expectedPublicCliCommand(checkout.againAsRun("pull"))],
            },
            warnings: SKIPPED_WARNINGS,
          });
        });

        it("writes nothing a deploy could publish", async () => {
          const project = await aSetUpApp();
          await project.deployData();
          const checkout = await aFreshCheckoutOf(project);

          await checkout.run(["pull", "--dry-run", "--json"]);

          expect(await checkout.deploy()).toFail();
        });
      });
    });

    describe("rendered for a terminal", () => {
      it("says what it wrote", async () => {
        const project = await aSetUpApp();
        const deployed = await project.deployData();
        const checkout = await aFreshCheckoutOf(project);

        const result = await checkout.run(["pull"]);

        expect(result).toPrint(`Pulled 2 files from ${short(deployed.revision)}`);
      });

      it("lists every file it wrote", async () => {
        const project = await aSetUpApp();
        await project.deployData();
        const checkout = await aFreshCheckoutOf(project);

        const result = await checkout.run(["pull"]);

        expect(result).toPrint(
          "Files written:\n  .zitadel/flows/default-login.json\n  .zitadel/schemas/human-user.json",
        );
      });

      it("suggests a deploy once", async () => {
        const project = await aSetUpApp();
        await project.deployData();
        const checkout = await aFreshCheckoutOf(project);

        const result = await checkout.run(["pull"]);

        expect(result).toSayOnce(
          expectedPublicCliCommand(checkout.againAsRun("deploy --message '<what changed>'")),
        );
      });

      it.each(SKIPPED_WARNINGS)("warns once that %s", async (warning) => {
        const project = await aSetUpApp();
        await project.deployData();
        const checkout = await aFreshCheckoutOf(project);

        const result = await checkout.run(["pull"]);

        expect(result).toSayOnce(warning);
      });

      it("headlines a dry run the way it headlines it in JSON", async () => {
        const project = await aSetUpApp();
        const deployed = await project.deployData();
        const checkout = await aFreshCheckoutOf(project);

        const result = await checkout.run(["pull", "--dry-run"]);

        expect(result).toPrint(`Would write 2 files from ${short(deployed.revision)} (dry run)`);
      });

      it("lists the files a dry run would write", async () => {
        const project = await aSetUpApp();
        await project.deployData();
        const checkout = await aFreshCheckoutOf(project);

        const result = await checkout.run(["pull", "--dry-run"]);

        expect(result).toPrint(
          "Files it would write:\n  .zitadel/flows/default-login.json\n  .zitadel/schemas/human-user.json",
        );
      });

      it("suggests the real pull after a dry run once", async () => {
        const project = await aSetUpApp();
        await project.deployData();
        const checkout = await aFreshCheckoutOf(project);

        const result = await checkout.run(["pull", "--dry-run"]);

        expect(result).toSayOnce(expectedPublicCliCommand(checkout.againAsRun("pull")));
      });

      it("says nothing is deployed without a full stop", async () => {
        const project = await anUndeployedEnvironment();

        const result = await project.run(["pull", "--env", "staging"]);

        expect(result).toSay("Nothing is deployed to the project yet (E_NOT_FOUND)");
      });
    });
  });
});
