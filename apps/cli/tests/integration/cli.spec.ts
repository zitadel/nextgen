import { execFile } from "node:child_process";
import { readdir, readFile } from "node:fs/promises";
import { join } from "node:path";
import { promisify } from "node:util";

import { describe, expect, it } from "vitest";

import { cliPackageRoot } from "@tests/helpers/oclif-build";
import { usePlatformMock } from "@tests/helpers/platform";
import { anApp, MOCK_SERVER_URL } from "@tests/helpers/project";
import {
  cliVersion,
  expectedPublicCliCommand,
  parseJson,
  runCliForTest,
} from "@tests/helpers/run-cli";
import { asTerminal, offTerminal } from "@tests/fixtures/terminal";

const platform = usePlatformMock();
const execFileAsync = promisify(execFile);

/** `"auth-method sso enable --flag"` and `"auth-method:sso:enable"` name the same id. */
function commandIdFromArgs(args: string): string | undefined {
  const words: string[] = [];
  for (const token of args.trim().split(/\s+/)) {
    if (!/^[a-z][\w:-]*$/.test(token)) break;
    words.push(token);
  }
  return words.length > 0 ? words.join(":") : undefined;
}

async function typescriptFiles(dir: string): Promise<string[]> {
  const entries = await readdir(dir, { withFileTypes: true });
  const files: string[] = [];
  for (const entry of entries) {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) {
      files.push(...(await typescriptFiles(path)));
    } else if (entry.isFile() && entry.name.endsWith(".ts")) {
      files.push(path);
    }
  }
  return files;
}

/** Every command id the source suggests through `Spelling#command` or copy. */
async function suggestedCommandIds(): Promise<Set<string>> {
  const commands = new Set<string>();
  for (const file of await typescriptFiles(join(import.meta.dirname, "../../src"))) {
    const source = await readFile(file, "utf8");
    for (const match of source.matchAll(/Spelling\.at\([^)]*\)\.command\(\s*(["`])([^"`$]*)/g)) {
      const id = commandIdFromArgs(match[2]!);
      if (id) commands.add(id);
    }
    for (const match of source.matchAll(/["`]zitadel\s+([^"`$]*)/g)) {
      const id = commandIdFromArgs(match[1] ?? "");
      if (id) commands.add(id);
    }
  }
  return commands;
}

/**
 * What a project's environment lacks when a deploy runs before the project exists, as the
 * envelope says it.
 */
const CONSULTED = [
  "--server",
  "process environment",
  ".env.development.local",
  ".env.local",
  ".env.development",
  ".env",
  ".zitadel/secret",
];

/**
 * How the refusal tells the developer to give the project an id.
 */
const NOT_SET_UP_HINT = `Consulted, in order: ${CONSULTED.join(", ")}. Set ZITADEL_PROJECT_ID in .env.development.local or the process environment, or create the project.`;

/**
 * What the envelope says of a directory with no local server started in it.
 */
const NO_LOCAL_SERVER = {
  lifecycle: "missing",
  runtime: { configured: false },
  docker: { available: true, container_exists: false, container_running: false },
  health: { healthy: false },
};

describe("the cli", () => {
  describe("against an invalid server", () => {
    describe("that is not a zitadel api", () => {
      it("fails", async () => {
        const app = await anApp();
        platform.isNotZitadel();

        const result = await app.deploy();

        expect(app.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: cliVersion.version,
          command: "deploy",
          source: MOCK_SERVER_URL,
          code: "E_VALIDATION",
          message: "ZITADEL_PROJECT_ID is not set for the development environment",
          hint: NOT_SET_UP_HINT,
          next_commands: [
            expectedPublicCliCommand(`project create --origin '<url>' --cwd ${app.path}`),
          ],
          details: {
            environment: "development",
            variable: "ZITADEL_PROJECT_ID",
            consulted: CONSULTED,
          },
        });
      });
    });

    describe("that is down", () => {
      it("fails", async () => {
        const app = await anApp();
        platform.isUnavailable();

        const result = await app.deploy();

        expect(app.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: cliVersion.version,
          command: "deploy",
          source: MOCK_SERVER_URL,
          code: "E_VALIDATION",
          message: "ZITADEL_PROJECT_ID is not set for the development environment",
          hint: NOT_SET_UP_HINT,
          next_commands: [
            expectedPublicCliCommand(`project create --origin '<url>' --cwd ${app.path}`),
          ],
          details: {
            environment: "development",
            variable: "ZITADEL_PROJECT_ID",
            consulted: CONSULTED,
          },
        });
      });
    });

    describe("that refuses connections", () => {
      it("fails", async () => {
        const app = await anApp();
        platform.refusesConnections();

        const result = await app.deploy();

        expect(app.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: cliVersion.version,
          command: "deploy",
          source: MOCK_SERVER_URL,
          code: "E_VALIDATION",
          message: "ZITADEL_PROJECT_ID is not set for the development environment",
          hint: NOT_SET_UP_HINT,
          next_commands: [
            expectedPublicCliCommand(`project create --origin '<url>' --cwd ${app.path}`),
          ],
          details: {
            environment: "development",
            variable: "ZITADEL_PROJECT_ID",
            consulted: CONSULTED,
          },
        });
      });
    });
  });

  describe("against a valid server", () => {
    describe("--json", () => {
      it("names the failure when run before the project exists", async () => {
        const app = await anApp();

        const result = await app.deploy();

        expect(app.envelopeOf(result)).toEqual({
          status: "error",
          cli_version: cliVersion.version,
          command: "deploy",
          source: MOCK_SERVER_URL,
          code: "E_VALIDATION",
          message: "ZITADEL_PROJECT_ID is not set for the development environment",
          hint: NOT_SET_UP_HINT,
          next_commands: [
            expectedPublicCliCommand(`project create --origin '<url>' --cwd ${app.path}`),
          ],
          details: {
            environment: "development",
            variable: "ZITADEL_PROJECT_ID",
            consulted: CONSULTED,
          },
        });
      });

      it("exits as a validation failure does", async () => {
        const app = await anApp();

        const result = await app.deploy();

        expect(result).toFailWith("E_VALIDATION");
      });

      it("points at project create as the way out", async () => {
        const app = await anApp();

        const result = await app.deploy();

        expect(result).toSuggestExactly(`project create --origin '<url>' --cwd ${app.path}`);
      });

      it("has no server of its own when nothing names one", async () => {
        const app = await anApp();

        const result = await app.runWithoutServer(["status", "--json"]);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "status",
          source: "",
          status: "ok",
          data: {
            title: "Checked the status of the project",
            server: NO_LOCAL_SERVER,
            project: {
              lifecycle: "not-configured",
              message: "zitadel.json has not been created yet.",
            },
            next_actions: [
              "From your app's directory, create a project with the URL the app is served from, then deploy its configuration. An agent connected to Zitadel does it with the zitadel-add-login skill.",
            ],
            next_commands: [
              expectedPublicCliCommand(`start --cwd ${app.path}`),
              expectedPublicCliCommand(
                `project create --origin '<url>' --server local --cwd ${app.path}`,
              ),
            ],
          },
          warnings: [],
        });
      });

      it("takes the server from ZITADEL_URL in the project's env file", async () => {
        const app = await anApp();
        await app.bindEnvironment("development", {
          ZITADEL_URL: "https://self.example",
          ZITADEL_PROJECT_ID: "existing",
        });

        const result = await app.runWithoutServer(["status", "--json"]);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "status",
          source: "https://self.example",
          status: "ok",
          data: {
            title: "Checked the status of the project",
            server: NO_LOCAL_SERVER,
            project: {
              lifecycle: "not-configured",
              message: "zitadel.json has not been created yet.",
            },
            next_actions: [
              "From your app's directory, create a project with the URL the app is served from, then deploy its configuration. An agent connected to Zitadel does it with the zitadel-add-login skill.",
            ],
            next_commands: [
              expectedPublicCliCommand(`start --cwd ${app.path}`),
              expectedPublicCliCommand(
                `project create --origin '<url>' --server local --cwd ${app.path}`,
              ),
            ],
          },
          warnings: [],
        });
      });

      it("ignores the server named in zitadel.json", async () => {
        const app = await anApp();
        await app.writeConfig({
          $schema: "./.zitadel/meta/project.json",
          project: "existing",
          server: "https://self.example",
        });

        const result = await app.runWithoutServer(["status", "--json"]);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "status",
          source: "",
          status: "ok",
          data: {
            title: "Checked the status of the project",
            server: NO_LOCAL_SERVER,
            project: {
              lifecycle: "orphaned-config",
              project_id: "existing",
              message: "zitadel.json exists but .zitadel/secret is missing.",
            },
            next_actions: [],
            next_commands: [
              expectedPublicCliCommand(`start --cwd ${app.path}`),
              expectedPublicCliCommand(`doctor --fix --cwd ${app.path}`),
            ],
          },
          warnings: [],
        });
      });

      it("only ever suggests commands a user can run", async () => {
        const listed = await runCliForTest(["commands", "--json"]);
        expect(listed).toSucceed();
        const visible = new Set(
          (parseJson(listed.stdout) as { data: { result: Array<{ id?: unknown }> } }).data.result
            .map((command) => command.id)
            .filter((id): id is string => typeof id === "string"),
        );

        const suggested = await suggestedCommandIds();

        expect([...suggested].sort()).toEqual(
          expect.arrayContaining(["deploy", "doctor", "project:create"]),
        );
        for (const command of suggested) {
          expect(visible, `${command} is suggested but not a visible command`).toContain(command);
        }
      });
    });

    describe("global flags", () => {
      it("accepts -v as the short form of --verbose", async () => {
        const app = await anApp();

        const result = await app.runWithoutServer(["status", "-v", "--json"]);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "status",
          source: "",
          status: "ok",
          data: {
            title: "Checked the status of the project",
            server: NO_LOCAL_SERVER,
            project: {
              lifecycle: "not-configured",
              message: "zitadel.json has not been created yet.",
            },
            next_actions: [
              "From your app's directory, create a project with the URL the app is served from, then deploy its configuration. An agent connected to Zitadel does it with the zitadel-add-login skill.",
            ],
            next_commands: [
              expectedPublicCliCommand(`start --cwd ${app.path}`),
              expectedPublicCliCommand(
                `project create --origin '<url>' --server local --cwd ${app.path}`,
              ),
            ],
          },
          warnings: [],
        });
      });

      it("rejects an unrecognised short flag", async () => {
        const result = await runCliForTest(["resources", "-Z", "--json"]);

        expect(parseJson(result.stdout)).toEqual({
          status: "error",
          cli_version: cliVersion.version,
          command: "resources",
          source: "",
          code: "E_VALIDATION",
          message: "Nonexistent flag: -Z",
          next_commands: [expectedPublicCliCommand("resources --help")],
        });
      });

      it("exits as a validation failure does for an unrecognised short flag", async () => {
        const result = await runCliForTest(["resources", "-Z", "--json"]);

        expect(result).toFailWith("E_VALIDATION");
      });

      it.each([["resources"], ["status"], ["logs"]])("accepts -h on %s", async (command) => {
        const result = await runCliForTest([command, "-h"]);

        expect(result).toPrint("USAGE");
      });

      /**
       * Colour itself is not asserted here, and an assertion about it would
       * mislead: picocolors decides colour when it loads, from the
       * real process streams, so a run in this harness emits no escape byte
       * whatever the flags say — a check for their absence would hold against
       * any implementation, broken ones included. What a run decides is pinned
       * in `tests/unit/cli/core/base-source.test.ts`, and that no command
       * decides for itself is enforced by `biome-plugins/no-own-colour.grit`.
       */
      it("accepts --no-color", async () => {
        const app = await anApp();

        const result = await app.runWithoutServer(["status", "--no-color", "--json"]);

        expect(app.envelopeOf(result)).toEqual({
          cli_version: cliVersion.version,
          command: "status",
          source: "",
          status: "ok",
          data: {
            title: "Checked the status of the project",
            server: NO_LOCAL_SERVER,
            project: {
              lifecycle: "not-configured",
              message: "zitadel.json has not been created yet.",
            },
            next_actions: [
              "From your app's directory, create a project with the URL the app is served from, then deploy its configuration. An agent connected to Zitadel does it with the zitadel-add-login skill.",
            ],
            next_commands: [
              expectedPublicCliCommand(`start --cwd ${app.path}`),
              expectedPublicCliCommand(
                `project create --origin '<url>' --server local --cwd ${app.path}`,
              ),
            ],
          },
          warnings: [],
        });
      });
    });

    describe("for a command that does not exist", () => {
      describe("--json", () => {
        it("prints one error envelope naming the command and the topic's help", async () => {
          const result = await runCliForTest(["team", "delete", "x", "--json"]);

          expect(parseJson(result.stdout)).toEqual({
            status: "error",
            cli_version: cliVersion.version,
            command: "team:delete",
            source: "",
            code: "E_VALIDATION",
            message: "team delete is not a zitadel command",
            next_commands: [expectedPublicCliCommand("team --help")],
          });
        });

        it("prints one error envelope with the commands it was close to", async () => {
          const result = await runCliForTest(["variable", "lst", "--json"]);

          expect(parseJson(result.stdout)).toEqual({
            status: "error",
            cli_version: cliVersion.version,
            command: "variable:lst",
            source: "",
            code: "E_VALIDATION",
            message: "variable lst is not a zitadel command",
            next_commands: [
              expectedPublicCliCommand("variable list --help"),
              expectedPublicCliCommand("variable --help"),
            ],
          });
        });

        it("points at the CLI's help when nothing is close", async () => {
          const result = await runCliForTest(["frobnicate", "--json"]);

          expect(parseJson(result.stdout)).toEqual({
            status: "error",
            cli_version: cliVersion.version,
            command: "frobnicate",
            source: "",
            code: "E_VALIDATION",
            message: "frobnicate is not a zitadel command",
            next_commands: [expectedPublicCliCommand("--help")],
          });
        });

        it("names the word that is no command however many words follow it", async () => {
          const words = Array.from({ length: 6000 }, (_, at) => {
            return `w${at}`;
          });

          const result = await execFileAsync(
            process.execPath,
            [join(cliPackageRoot, "bin/run.js"), "frobnicate", ...words, "--json"],
            { env: { ...process.env, DO_NOT_TRACK: "1" }, maxBuffer: 1 << 24 },
          ).catch((failed: { stdout: string; code: number }) => failed);

          expect(parseJson(result.stdout)).toMatchObject({
            code: "E_VALIDATION",
            message: "frobnicate is not a zitadel command",
          });
        });

        const refusals = [
          [
            "a short typo of a subcommand",
            ["env", "lis"],
            "env:lis",
            "env lis is not a zitadel command",
            ["env list --help", "env --help"],
            127,
          ],
          [
            "a mistyped subcommand of a command with subcommands",
            ["env", "ls"],
            "env:ls",
            "env ls is not a zitadel command",
            ["env --help"],
            127,
          ],
          [
            "a typo only in case",
            ["DEPLOY"],
            "DEPLOY",
            "DEPLOY is not a zitadel command",
            ["deploy --help"],
            127,
          ],
          [
            "the plural of a noun alone",
            ["policies"],
            "policies",
            "policies is not a zitadel command",
            ["policy --help"],
            127,
          ],
          [
            "a word after a plural that is no command of its noun",
            ["policies", "lst"],
            "policy:lst",
            "policy lst is not a zitadel command",
            ["policy list --help", "policy --help"],
            127,
          ],
          [
            "flags the command it meant takes",
            ["--env", "staging", "variable", "lst"],
            "variable:lst",
            "variable lst is not a zitadel command",
            ["variable list --help", "variable --help"],
            127,
          ],
          [
            "a word a real command does not take",
            ["deploy", "extra"],
            "deploy",
            "deploy does not take the argument typed after it",
            ["deploy --help"],
            3,
          ],
          [
            "a typo of a hidden subcommand",
            ["autocomplete:crete"],
            "autocomplete",
            "autocomplete does not take the argument typed after it",
            ["autocomplete --help"],
            3,
          ],
        ] as const;

        it.each(refusals)(
          "answers %s with one envelope",
          async (_, argv, command, message, next) => {
            const result = await runCliForTest([...argv, "--json"]);

            expect(parseJson(result.stdout)).toEqual({
              status: "error",
              cli_version: cliVersion.version,
              command,
              source: "",
              code: "E_VALIDATION",
              message,
              next_commands: next.map((step) => expectedPublicCliCommand(step)),
            });
          },
        );

        it.each(refusals)("exits %s with its own code", async (_, argv, _c, _m, _n, exitCode) => {
          const result = await runCliForTest([...argv, "--json"]);

          expect(result).toExitWith(exitCode);
        });

        it.each([
          [
            "a flag before the words",
            ["--json", "statu"],
            "statu",
            "statu is not a zitadel command",
            ["status --help"],
          ],
          [
            "a flag and its value before the words",
            ["--cwd", "/tmp", "statu", "--json"],
            "statu",
            "statu is not a zitadel command",
            ["status --help"],
          ],
          ["no words at all", ["--json"], "(default)", "That is not a zitadel command", ["--help"]],
          [
            "the value of a flag no command declares",
            ["--token", "SECRET", "--json"],
            "(default)",
            "That is not a zitadel command",
            ["--help"],
          ],
          [
            "the value of a short flag no command declares",
            ["-x", "SECRET", "--json"],
            "(default)",
            "That is not a zitadel command",
            ["--help"],
          ],
          [
            "the value of a cluster of short flags no command declares",
            ["-xy", "SECRET", "--json"],
            "(default)",
            "That is not a zitadel command",
            ["--help"],
          ],
          [
            "a flag with colons in its value",
            ["--token:secret:credential:frobnicate", "--json"],
            "(default)",
            "That is not a zitadel command",
            ["--help"],
          ],
          [
            "a switch another command declares before the words",
            ["--plain", "statu", "--json"],
            "statu",
            "statu is not a zitadel command",
            ["status --help"],
          ],
          [
            "a switch another command declares before a topic",
            ["--plain", "variable", "lst", "--json"],
            "variable:lst",
            "variable lst is not a zitadel command",
            ["variable list --help", "variable --help"],
          ],
          [
            "a short flag no base flag has before --json",
            ["variable", "lst", "-f", "--json"],
            "variable:lst",
            "variable lst is not a zitadel command",
            ["variable list --help", "variable --help"],
          ],
          [
            "a switch whose own name starts with no-",
            ["--no-open", "statu", "--json"],
            "statu",
            "statu is not a zitadel command",
            ["status --help"],
          ],
          [
            "a switch turned off with no-",
            ["--no-color", "statu", "--json"],
            "statu",
            "statu is not a zitadel command",
            ["status --help"],
          ],
          [
            "a word of only spaces",
            [" ", "--json"],
            "(default)",
            "That is not a zitadel command",
            ["--help"],
          ],
          [
            "a flag-like word after a pass-through nothing came before",
            ["--json", "--", "-x", "SECRET"],
            "(default)",
            "That is not a zitadel command",
            ["--help"],
          ],
          [
            "a word after a word of only spaces",
            [" ", "SECRET", "--json"],
            "(default)",
            "That is not a zitadel command",
            ["--help"],
          ],
          [
            "the values of a flag that takes every word after it",
            ["--origin", "a", "SECRET", "statu", "--json"],
            "(default)",
            "That is not a zitadel command",
            ["--help"],
          ],
          [
            "a word after a pass-through nothing came before",
            ["--json", "--", "frobnicate"],
            "frobnicate",
            "frobnicate is not a zitadel command",
            ["--help"],
          ],
          [
            "a short flag cluster that takes the value after it",
            ["-nc", "/tmp", "statu", "--json"],
            "statu",
            "statu is not a zitadel command",
            ["status --help"],
          ],
        ])("answers %s by what was typed", async (_, argv, command, message, next) => {
          const result = await runCliForTest(argv);

          expect(parseJson(result.stdout)).toEqual({
            status: "error",
            cli_version: cliVersion.version,
            command,
            source: "",
            code: "E_VALIDATION",
            message,
            next_commands: next.map((step) => expectedPublicCliCommand(step)),
          });
        });

        it("prints no envelope for a --json typed as another flag's value", async () => {
          const result = await runCliForTest(["--cwd", "--json", "statu"]);

          expect(result.stdout).toBe("");
        });

        it("prints no envelope for a --json after the pass-through", async () => {
          const result = await runCliForTest(["frobnicate", "--", "--json"]);

          expect(result.stdout).toBe("");
        });

        it("writes nothing to stderr", async () => {
          const result = await runCliForTest(["team", "delete", "x", "--json"]);

          expect(result.stderr).toBe("");
        });
      });

      describe("piped", () => {
        it("prints the error on stderr", async () => {
          const result = await offTerminal(() => runCliForTest(["team", "delete", "x"]));

          expect(result.stderr).toBe(
            [
              "Error: team delete is not a zitadel command (E_VALIDATION)",
              "",
              "Next:",
              `  $ ${expectedPublicCliCommand("team --help")}`,
              "",
            ].join("\n"),
          );
        });

        it("prints nothing on stdout", async () => {
          const result = await offTerminal(() => runCliForTest(["team", "delete", "x"]));

          expect(result.stdout).toBe("");
        });
      });

      describe("rendered for a terminal", () => {
        it("prints the error and offers no prompt to run another command", async () => {
          const result = await asTerminal(() =>
            runCliForTest(["team", "delete", "x", "--dry-run"], { NO_COLOR: "1" }),
          );

          expect(result.stderr).toBe(
            [
              "Error: team delete is not a zitadel command (E_VALIDATION)",
              "",
              "Next:",
              `  $ ${expectedPublicCliCommand("team --help")}`,
              "",
            ].join("\n"),
          );
        });

        it("names the command it was close to as one to type", async () => {
          const result = await asTerminal(() =>
            runCliForTest(["variable", "lst"], { NO_COLOR: "1" }),
          );

          expect(result.stderr).toContain(
            `  $ ${expectedPublicCliCommand("variable list --help")}`,
          );
        });
      });
    });
  });
});
