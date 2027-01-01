import { describe, expect } from "vitest";

import {
  aProject,
  aSchema,
  commandJson,
  commandText,
  DEFAULT_SCHEMA,
  SCHEMA_FILE,
  writeProject,
} from "@tests/helpers/sign-in-methods";
import { authMethods, type ConfigDocuments } from "@tests/helpers/config";
import { it } from "@tests/fixtures";
import { readJson } from "@tests/helpers/local-project";
import {
  expectedPublicCliCommand,
  parseJson,
  runCliForTest,
  stripAnsi,
} from "@tests/helpers/run-cli";

/**
 * A schema that signs in with a password or with Google.
 */
const PASSWORD_AND_GOOGLE = {
  password: { enabled: true },
  sso: { enabled: true, providers: ["google"] },
};

/**
 * A schema whose only way to sign in is Google.
 */
const GOOGLE_ONLY = { password: { enabled: false }, sso: { enabled: true, providers: ["google"] } };

/**
 * Where a schema records its SSO providers.
 */
const SSO_ENTRY = ["x-auth-methods", "sso"];

/**
 * Where the second schema of a Project lives.
 */
const STAFF_SCHEMA_FILE = ".zitadel/schemas/staff.json";

/**
 * Where the Google connection lives.
 */
const GOOGLE_CONNECTION_FILE = ".zitadel/connections/google.json";

/**
 * The Google connection `connection add` writes, naming its credentials as project
 * variables.
 */
const GOOGLE_CONNECTION = {
  slug: "google",
  protocol: "oidc",
  display_name: "Google",
  oidc: {
    issuer: "https://accounts.google.com",
    client_id: "${{ GOOGLE_CLIENT_ID }}",
    client_secret: "${{ GOOGLE_CLIENT_SECRET }}",
  },
};

/**
 * The Google connection with no `oidc` block, which leaves both credential
 * variables to its slug.
 */
const GOOGLE_CONNECTION_BY_SLUG = {
  slug: GOOGLE_CONNECTION.slug,
  protocol: GOOGLE_CONNECTION.protocol,
  display_name: GOOGLE_CONNECTION.display_name,
};

/**
 * A GitHub connection, naming credential variables of its own.
 */
const GITHUB_CONNECTION = {
  slug: "github",
  protocol: "oidc",
  display_name: "GitHub",
  oidc: {
    issuer: "https://github.com",
    client_id: "${{ GITHUB_CLIENT_ID }}",
    client_secret: "${{ GITHUB_CLIENT_SECRET }}",
  },
};

/**
 * The notice that the Google connection and both its variables stay.
 */
const CONNECTION_KEPT =
  ".zitadel/connections/google.json and the project variables GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET stay, " +
  "so adding google again does not ask for its credentials. Deploys publish the connection until " +
  "you delete the file; the server keeps it either way, as deleting a connection is not supported yet.";

/**
 * The warning for a schema left with no way to sign in.
 */
const LEFT_WITHOUT_SIGN_IN =
  "default-human-user is left with no way to sign in. Its users can only be managed through the API.";

/**
 * The warning a dry run gives for a schema that would be left with no way to sign in.
 */
const WOULD_BE_LEFT_WITHOUT_SIGN_IN =
  "default-human-user would be left with no way to sign in. Its users can only be managed through the API.";

/**
 * The refusal of a provider the schema neither offers nor has a connection for.
 */
const UNKNOWN_PROVIDER = "default-human-user has no provider named gogle";

/**
 * A Project as `connection add` leaves it for these providers, with the Google
 * connection beside it.
 *
 * @param providers - The providers the schema offers.
 * @returns The documents.
 */
function anEnabledProject(providers: readonly string[]): ConfigDocuments {
  return {
    ...aProject({ password: { enabled: true }, sso: { enabled: true, providers } }),
    connections: { "google.json": GOOGLE_CONNECTION },
  };
}

/**
 * A Project that offers Google from its schema.
 */
const GOOGLE_OFFERED = aProject(PASSWORD_AND_GOOGLE);

/**
 * A Project that offers Google, beside a GitHub connection the schema does not
 * offer.
 */
const GITHUB_NOT_OFFERED: ConfigDocuments = {
  ...GOOGLE_OFFERED,
  connections: { "github.json": GITHUB_CONNECTION },
};

describe("connection remove", () => {
  describe("when the schema offers the provider", () => {
    it("removes the provider from the schema", async ({ dir }) => {
      await writeProject(dir, GOOGLE_OFFERED);

      await runCliForTest(commandJson(dir, "connection", "remove", "google"));

      expect(await readJson(dir, SCHEMA_FILE)).toHaveProperty(SSO_ENTRY, { enabled: false });
    });

    it("carries the headline it draws as data.title", async ({ dir }) => {
      await writeProject(dir, GOOGLE_OFFERED);

      const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

      expect(parseJson(result.stdout)).toMatchObject({
        data: { title: expect.stringMatching(/^Removed google from /) },
      });
    });

    it("reports the files it changed and what is left", async ({ dir }) => {
      await writeProject(dir, GOOGLE_OFFERED);

      const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

      expect(parseJson(result.stdout)).toMatchObject({
        data: {
          method: "sso",
          provider: "google",
          changed: [SCHEMA_FILE],
          usable: ["password"],
        },
      });
    });

    it("lists a dry run and a deploy, with --cwd, as the next commands", async ({ dir }) => {
      await writeProject(dir, GOOGLE_OFFERED);

      const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

      expect(parseJson(result.stdout)).toMatchObject({
        data: {
          next_args: [
            ["deploy", "--dry-run", "--cwd", dir],
            ["deploy", "--message", "<what changed>", "--cwd", dir],
          ],
        },
      });
    });
  });

  describe("with other providers", () => {
    it("keeps the other providers in the schema", async ({ dir }) => {
      await writeProject(
        dir,
        aProject({
          password: { enabled: true },
          sso: { enabled: true, providers: ["google", "github"] },
        }),
      );

      await runCliForTest(commandJson(dir, "connection", "remove", "google"));

      expect(await readJson(dir, SCHEMA_FILE)).toHaveProperty(SSO_ENTRY, {
        enabled: true,
        providers: ["github"],
      });
    });
  });

  describe("with --dry-run", () => {
    it("reports the preview as a dry run", async ({ dir }) => {
      await writeProject(dir, GOOGLE_OFFERED);

      const result = await runCliForTest(
        commandJson(dir, "connection", "remove", "google", "--dry-run"),
      );

      expect(parseJson(result.stdout)).toMatchObject({ status: "ok", data: { dry_run: true } });
    });

    it("carries the headline it draws as data.title", async ({ dir }) => {
      await writeProject(dir, GOOGLE_OFFERED);

      const result = await runCliForTest(
        commandJson(dir, "connection", "remove", "google", "--dry-run"),
      );

      expect(parseJson(result.stdout)).toMatchObject({
        data: { title: expect.stringMatching(/^Would remove google from .* \(dry run\)$/) },
      });
    });

    it("suggests the real command", async ({ dir }) => {
      await writeProject(dir, GOOGLE_OFFERED);

      const result = await runCliForTest(
        commandJson(dir, "connection", "remove", "google", "--dry-run"),
      );

      expect(parseJson(result.stdout)).toMatchObject({
        data: {
          next_commands: [expectedPublicCliCommand(`connection remove google --cwd ${dir}`)],
        },
      });
    });

    it("leaves the schema as it was", async ({ dir }) => {
      await writeProject(dir, GOOGLE_OFFERED);

      await runCliForTest(commandJson(dir, "connection", "remove", "google", "--dry-run"));

      expect(await readJson(dir, SCHEMA_FILE)).toHaveProperty(SSO_ENTRY, PASSWORD_AND_GOOGLE.sso);
    });

    it("lists the files it would change", async ({ dir }) => {
      await writeProject(dir, GOOGLE_OFFERED);

      const result = await runCliForTest(
        commandJson(dir, "connection", "remove", "google", "--dry-run"),
      );

      expect(parseJson(result.stdout)).toMatchObject({
        data: { changed: [SCHEMA_FILE] },
      });
    });
  });

  describe("with --schema", () => {
    const twoSchemas: ConfigDocuments = {
      schemas: {
        "default-human-user.json": aSchema(PASSWORD_AND_GOOGLE),
        "staff.json": aSchema(PASSWORD_AND_GOOGLE, "staff"),
      },
    };

    it("changes the named schema", async ({ dir }) => {
      await writeProject(dir, twoSchemas);

      await runCliForTest(commandJson(dir, "connection", "remove", "google", "--schema", "staff"));

      expect(await readJson(dir, STAFF_SCHEMA_FILE)).toHaveProperty(SSO_ENTRY, {
        enabled: false,
      });
    });

    it("leaves the other schema alone", async ({ dir }) => {
      await writeProject(dir, twoSchemas);

      await runCliForTest(commandJson(dir, "connection", "remove", "google", "--schema", "staff"));

      expect(await readJson(dir, SCHEMA_FILE)).toHaveProperty(SSO_ENTRY, PASSWORD_AND_GOOGLE.sso);
    });
  });

  describe("with a provider that has a connection the schema does not offer", () => {
    it("succeeds", async ({ dir }) => {
      await writeProject(dir, GITHUB_NOT_OFFERED);

      const result = await runCliForTest(commandJson(dir, "connection", "remove", "github"));

      expect(result.exitCode).toBe(0);
    });

    it("changes nothing", async ({ dir }) => {
      await writeProject(dir, GITHUB_NOT_OFFERED);

      const result = await runCliForTest(commandJson(dir, "connection", "remove", "github"));

      expect(parseJson(result.stdout)).toMatchObject({
        data: { changed: [], next_commands: [] },
      });
    });

    it("says once that nothing changed", async ({ dir }) => {
      await writeProject(dir, GITHUB_NOT_OFFERED);

      const result = await runCliForTest(commandText(dir, "connection", "remove", "github"));

      expect(
        (result.stdout + result.stderr).split(
          "default-human-user does not offer github, so nothing changed",
        ),
      ).toHaveLength(2);
    });

    it("closes a dry run on a headline that says it is one", async ({ dir }) => {
      await writeProject(dir, GITHUB_NOT_OFFERED);

      const result = await runCliForTest(
        commandText(dir, "connection", "remove", "github", "--dry-run"),
      );

      expect(stripAnsi(result.stdout)).toContain(
        "default-human-user does not offer github, so nothing would change (dry run)",
      );
    });
  });

  describe("when connection add left a connection behind", () => {
    it("names the connection file and its variables", async ({ dir }) => {
      await writeProject(dir, anEnabledProject(["google"]));

      const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

      expect(parseJson(result.stdout)).toMatchObject({
        data: {
          notices: [{ severity: "info", message: CONNECTION_KEPT }],
        },
      });
    });

    it("keeps the connection file as it was", async ({ dir }) => {
      await writeProject(dir, anEnabledProject(["google"]));

      await runCliForTest(commandJson(dir, "connection", "remove", "google"));

      expect(await readJson(dir, GOOGLE_CONNECTION_FILE)).toEqual(GOOGLE_CONNECTION);
    });

    it("says how to remove the connection: the file first, then its variables", async ({ dir }) => {
      await writeProject(dir, anEnabledProject(["google"]));

      const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

      expect(parseJson(result.stdout)).toMatchObject({
        data: {
          next_actions: [
            "To stop publishing the connection, delete .zitadel/connections/google.json before the deploy below.",
            "Once that deploy is live, remove its credentials: " +
              `${expectedPublicCliCommand(`variable rm GOOGLE_CLIENT_ID --cwd ${dir}`)} and ` +
              expectedPublicCliCommand(`variable rm GOOGLE_CLIENT_SECRET --cwd ${dir}`),
          ],
        },
      });
    });

    it("aims the variable rm commands at the environment the run named", async ({ dir }) => {
      await writeProject(dir, anEnabledProject(["google"]));

      const result = await runCliForTest(
        commandJson(dir, "connection", "remove", "google", "--env", "production"),
      );

      expect(parseJson(result.stdout)).toHaveProperty(
        ["data", "next_actions", 1],
        "Once that deploy is live, remove its credentials: " +
          `${expectedPublicCliCommand(`variable rm GOOGLE_CLIENT_ID --env production --cwd ${dir}`)} and ` +
          expectedPublicCliCommand(
            `variable rm GOOGLE_CLIENT_SECRET --env production --cwd ${dir}`,
          ),
      );
    });

    it.for([
      ".zitadel/connections/google.json and the project variables GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET stay",
      "deleting a connection is not supported yet",
    ])("says in its text output: %s", async (said, { dir }) => {
      await writeProject(dir, anEnabledProject(["google"]));

      const result = await runCliForTest(commandText(dir, "connection", "remove", "google"));

      expect(result.stdout + result.stderr).toContain(said);
    });

    describe("when another schema offers the provider", () => {
      const enabled = anEnabledProject(["google"]);
      const sharedBySchema: ConfigDocuments = {
        ...enabled,
        schemas: { ...enabled.schemas, "staff.json": aSchema(PASSWORD_AND_GOOGLE, "staff") },
      };

      it("says the connection stays", async ({ dir }) => {
        await writeProject(dir, sharedBySchema);

        const result = await runCliForTest(
          commandJson(dir, "connection", "remove", "google", "--schema", DEFAULT_SCHEMA),
        );

        expect(parseJson(result.stdout)).toMatchObject({
          data: {
            notices: expect.arrayContaining([
              expect.objectContaining({
                message:
                  ".zitadel/connections/google.json stays: google is still offered by .zitadel/schemas/staff.json.",
              }),
            ]),
          },
        });
      });

      it("gives no way to remove the connection", async ({ dir }) => {
        await writeProject(dir, sharedBySchema);

        const result = await runCliForTest(
          commandJson(dir, "connection", "remove", "google", "--schema", DEFAULT_SCHEMA),
        );

        expect(parseJson(result.stdout)).not.toHaveProperty(["data", "next_actions"]);
      });
    });

    it("says what it would keep on a dry run", async ({ dir }) => {
      await writeProject(dir, anEnabledProject(["google"]));

      const result = await runCliForTest(
        commandJson(dir, "connection", "remove", "google", "--dry-run"),
      );

      expect(parseJson(result.stdout)).toMatchObject({
        status: "ok",
        data: {
          dry_run: true,
          notices: expect.arrayContaining([expect.objectContaining({ message: CONNECTION_KEPT })]),
        },
      });
    });

    it("writes nothing on a dry run", async ({ dir }) => {
      await writeProject(dir, anEnabledProject(["google"]));

      await runCliForTest(commandJson(dir, "connection", "remove", "google", "--dry-run"));

      expect(await readJson(dir, SCHEMA_FILE)).toHaveProperty(SSO_ENTRY, PASSWORD_AND_GOOGLE.sso);
    });

    it("leaves out a variable another connection still names", async ({ dir }) => {
      const enabled = anEnabledProject(["google"]);
      await writeProject(dir, {
        ...enabled,
        connections: {
          ...enabled.connections,
          "other.json": {
            ...GOOGLE_CONNECTION,
            slug: "other",
            oidc: { ...GOOGLE_CONNECTION.oidc, client_secret: "${{ OTHER_CLIENT_SECRET }}" },
          },
        },
      });

      const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

      expect(parseJson(result.stdout)).toMatchObject({
        data: {
          notices: expect.arrayContaining([
            expect.objectContaining({
              message: expect.stringContaining(
                ".zitadel/connections/google.json and the project variables GOOGLE_CLIENT_SECRET stay,",
              ),
            }),
          ]),
        },
      });
    });

    it("names a credential variable the file leaves to its slug", async ({ dir }) => {
      await writeProject(dir, {
        ...anEnabledProject(["google"]),
        connections: { "google.json": GOOGLE_CONNECTION_BY_SLUG },
      });

      const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

      expect(parseJson(result.stdout)).toMatchObject({
        data: {
          notices: expect.arrayContaining([expect.objectContaining({ message: CONNECTION_KEPT })]),
        },
      });
    });

    describe("when a connection file is not valid JSON", () => {
      const invalid = { ".zitadel/connections/acme.json": "{,}" };

      it("refuses, naming the file", async ({ dir }) => {
        await writeProject(dir, anEnabledProject(["google"]), invalid);

        const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

        expect(parseJson(result.stdout)).toMatchObject({
          status: "error",
          code: "E_VALIDATION",
          message:
            "1 configuration file is not valid:\n  - .zitadel/connections/acme.json: cannot be parsed: invalid JSON at line 1, column 2",
        });
      });

      it("writes nothing", async ({ dir }) => {
        await writeProject(dir, anEnabledProject(["google"]), invalid);

        await runCliForTest(commandJson(dir, "connection", "remove", "google"));

        expect(await readJson(dir, SCHEMA_FILE)).toHaveProperty(SSO_ENTRY, PASSWORD_AND_GOOGLE.sso);
      });
    });

    it("reports nothing kept when it changed nothing", async ({ dir }) => {
      const enabled = anEnabledProject(["google"]);
      await writeProject(dir, {
        ...enabled,
        connections: { ...enabled.connections, "github.json": GITHUB_CONNECTION },
      });

      const result = await runCliForTest(commandJson(dir, "connection", "remove", "github"));

      expect(parseJson(result.stdout)).toMatchObject({ data: { notices: [] } });
    });
  });

  describe("when it refuses", () => {
    describe("with a provider nothing offers and no connection names", () => {
      const googleConnected: ConfigDocuments = {
        ...GOOGLE_OFFERED,
        connections: { "google.json": GOOGLE_CONNECTION },
      };

      it("refuses it", async ({ dir }) => {
        await writeProject(dir, googleConnected);

        const result = await runCliForTest(commandJson(dir, "connection", "remove", "gogle"));

        expect(parseJson(result.stdout)).toMatchObject({
          code: "E_NOT_FOUND",
          message: UNKNOWN_PROVIDER,
        });
      });

      it("refuses it on a dry run too", async ({ dir }) => {
        await writeProject(dir, googleConnected);

        const result = await runCliForTest(
          commandJson(dir, "connection", "remove", "gogle", "--dry-run"),
        );

        expect(parseJson(result.stdout)).toMatchObject({ status: "error", code: "E_NOT_FOUND" });
      });

      it.for([
        { case: "a run", flags: [] },
        { case: "a dry run", flags: ["--dry-run"] },
      ])("exits 4 on $case", async ({ flags }, { dir }) => {
        await writeProject(dir, googleConnected);

        const result = await runCliForTest(
          commandJson(dir, "connection", "remove", "gogle", ...flags),
        );

        expect(result.exitCode).toBe(4);
      });

      it("writes nothing", async ({ dir }) => {
        await writeProject(dir, googleConnected);

        await runCliForTest(commandJson(dir, "connection", "remove", "gogle"));

        expect(await readJson(dir, SCHEMA_FILE)).toHaveProperty(SSO_ENTRY, PASSWORD_AND_GOOGLE.sso);
      });
    });

    it("asks for a provider and names the ones offered", async ({ dir }) => {
      await writeProject(
        dir,
        aProject({ password: { enabled: true }, sso: { enabled: true, providers: ["github"] } }),
      );

      const result = await runCliForTest(commandJson(dir, "connection", "remove"));

      expect(parseJson(result.stdout)).toMatchObject({
        code: "E_VALIDATION",
        message: "Name the connection to remove",
        hint: expect.stringContaining("default-human-user offers: github."),
      });
    });

    it("says when the schema offers no provider at all", async ({ dir }) => {
      await writeProject(dir, aProject(authMethods("password")));

      const result = await runCliForTest(commandJson(dir, "connection", "remove"));

      expect(parseJson(result.stdout)).toMatchObject({
        hint: expect.stringContaining("default-human-user offers: none."),
      });
    });

    describe("when it would remove the last way to sign in", () => {
      const googleOnly = aProject(GOOGLE_ONLY);

      it("refuses", async ({ dir }) => {
        await writeProject(dir, googleOnly);

        const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

        expect(parseJson(result.stdout)).toMatchObject({ code: "E_CONFIRMATION_REQUIRED" });
      });

      it("gives the --force re-run", async ({ dir }) => {
        await writeProject(dir, googleOnly);

        const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

        expect(parseJson(result.stdout)).toHaveProperty(
          ["details", "suggested_args", 0],
          ["connection", "remove", "google", "--schema", DEFAULT_SCHEMA, "--force", "--cwd", dir],
        );
      });

      it("writes nothing", async ({ dir }) => {
        await writeProject(dir, googleOnly);

        await runCliForTest(commandJson(dir, "connection", "remove", "google"));

        expect(await readJson(dir, SCHEMA_FILE)).toHaveProperty(SSO_ENTRY, GOOGLE_ONLY.sso);
      });

      it("suggests enabling password or passkey instead", async ({ dir }) => {
        await writeProject(dir, googleOnly);

        const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

        expect(parseJson(result.stdout)).toMatchObject({
          next_commands: [
            expectedPublicCliCommand(
              `connection remove google --schema default-human-user --force --cwd ${dir}`,
            ),
            expectedPublicCliCommand(
              `sign-in password enable --schema default-human-user --cwd ${dir}`,
            ),
            expectedPublicCliCommand(
              `sign-in passkey enable --schema default-human-user --cwd ${dir}`,
            ),
            expectedPublicCliCommand(
              `connection add '<name>' --schema default-human-user --cwd ${dir}`,
            ),
          ],
        });
      });

      it("removes it with --force", async ({ dir }) => {
        await writeProject(dir, googleOnly);

        const result = await runCliForTest(
          commandJson(dir, "connection", "remove", "google", "--force"),
        );

        expect(parseJson(result.stdout)).toMatchObject({ status: "ok" });
      });

      it("warns with --force that nobody can sign in", async ({ dir }) => {
        await writeProject(dir, googleOnly);

        const result = await runCliForTest(
          commandJson(dir, "connection", "remove", "google", "--force"),
        );

        expect(parseJson(result.stdout)).toMatchObject({
          warnings: expect.arrayContaining([LEFT_WITHOUT_SIGN_IN]),
        });
      });

      it("refuses on a dry run, as the real run does", async ({ dir }) => {
        await writeProject(dir, googleOnly);

        const result = await runCliForTest(
          commandJson(dir, "connection", "remove", "google", "--dry-run"),
        );

        expect(parseJson(result.stdout)).toMatchObject({
          code: "E_CONFIRMATION_REQUIRED",
          message: ".zitadel/schemas/default-human-user.json would have no way to sign in left",
        });
      });

      it("keeps the --force re-run of a dry run a preview, and the alternatives real", async ({
        dir,
      }) => {
        await writeProject(dir, googleOnly);

        const result = await runCliForTest(
          commandJson(dir, "connection", "remove", "google", "--dry-run"),
        );

        expect(parseJson(result.stdout)).toMatchObject({
          details: {
            suggested_args: [
              [
                "connection",
                "remove",
                "google",
                "--schema",
                DEFAULT_SCHEMA,
                "--force",
                "--dry-run",
                "--cwd",
                dir,
              ],
              ["sign-in", "password", "enable", "--schema", DEFAULT_SCHEMA, "--cwd", dir],
              ["sign-in", "passkey", "enable", "--schema", DEFAULT_SCHEMA, "--cwd", dir],
              ["connection", "add", "<name>", "--schema", DEFAULT_SCHEMA, "--cwd", dir],
            ],
          },
        });
      });

      it("previews it on a forced dry run, and warns", async ({ dir }) => {
        await writeProject(dir, googleOnly);

        const result = await runCliForTest(
          commandJson(dir, "connection", "remove", "google", "--dry-run", "--force"),
        );

        expect(parseJson(result.stdout)).toMatchObject({
          status: "ok",
          data: { dry_run: true },
          warnings: [WOULD_BE_LEFT_WITHOUT_SIGN_IN],
        });
      });
    });

    it("refuses a schema that points at an external url", async ({ dir }) => {
      await writeProject(dir, {
        schemas: {
          "default-human-user.json": {
            kind: "schema-url",
            url: "https://schemas.test.invalid/customers.json",
          },
        },
      });

      const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

      expect(parseJson(result.stdout)).toMatchObject({
        message: ".zitadel/schemas/default-human-user.json points at an external schema",
      });
    });

    it("refuses a project holding a file its contract refuses, naming the file", async ({
      dir,
    }) => {
      await writeProject(dir, aProject([]));

      const result = await runCliForTest(commandJson(dir, "connection", "remove", "google"));

      expect(parseJson(result.stdout)).toMatchObject({
        code: "E_VALIDATION",
        details: { problems: [expect.objectContaining({ path: SCHEMA_FILE })] },
      });
    });
  });
});
