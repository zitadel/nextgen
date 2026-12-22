import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { LocalServerError } from "@/lib/server/local/local-server-error";
import { describe, expect, it } from "vitest";

import { WORDINGS, type Advice, wordedError } from "@/cli/core/advice";
import { SERVER } from "@/constants";
import { BackendError, UnavailableError, responseFailure } from "@/lib/backend";
import { EnvironmentError, type EnvironmentReason } from "@/lib/environment";
import { ZitadelError, type ZitadelLibError } from "@/lib/errors";
import { GitDidNotStartError, RepositoryError } from "@/lib/git/errors";
import { IdpError } from "@/lib/idp";
import { ChecksError } from "@/lib/checks";
import { ProjectError, type ProjectReason } from "@/lib/project";
import { PublishError, type PublishReason } from "@/lib/publish/errors";
import { ServerUrlError } from "@/lib/server";
import { SignInError } from "@/lib/sign-in";
import { InstallError, ReleaseLookupError } from "@/lib/upgrade/errors";
import type { SuggestedCommand } from "@/lib/suggestion";
import { QuestionError, type QuestionReason } from "@/lib/ui/errors";
import { WizardDefinitionError } from "@/lib/wizard";
import {
  BrokenFilesError,
  BrokenFlowsError,
  ConfigError,
  ConflictError,
  InvalidHandleError,
  NotFoundError,
  SchemaNotFoundError,
} from "@/lib/zitadel";

/**
 * The row the table holds for a failure's reason, unfilled.
 *
 * @param error - The lib error.
 * @returns The row.
 */
function adviceOf(error: ZitadelLibError): Advice {
  const row = WORDINGS[error.reason];
  if (row === undefined) {
    throw new Error(`no wording for ${error.reason}`);
  }

  return row;
}

/**
 * What a failure is reported with once its row is filled.
 *
 * @param error - The lib error.
 * @returns The hint and the commands to run next, each left out when there is none.
 */
function filledOf(error: ZitadelLibError): Readonly<{ hint?: string; next?: unknown }> {
  const worded = wordedError(error, "/work");
  if (!(worded instanceof ZitadelError)) {
    throw new Error(`${error.reason} was not worded`);
  }

  return {
    ...(worded.hint === undefined ? {} : { hint: worded.hint }),
    ...(worded.nextCommands === undefined ? {} : { next: worded.nextCommands }),
  };
}

describe("backend", () => {
  const NETWORK_URL = "http://localhost:8080/connections";

  describe("the CLI's advice on a backend failure", () => {
    describe("when the request got no usable response", () => {
      it.each([
        ["unreachable", "Check your connection and the server URL (ZITADEL_URL or --server)."],
        [
          "timeout",
          "The server accepted the connection but did not answer in time. Check that it is healthy, then retry.",
        ],
        [
          "unreadable",
          "The server answered, but its response could not be read. Check any proxy between you and the server, then retry.",
        ],
      ] as const)("advises on a %s request", (reason, hint) => {
        const err = new UnavailableError(`GET ${NETWORK_URL} failed`, {
          url: NETWORK_URL,
          why: reason,
        });

        expect(wordedError(err, "/work")).toMatchObject({ code: "E_NETWORK", hint });
      });
    });

    describe("when a credential would cross the network unencrypted", () => {
      it("names the server and the two ways on", () => {
        const err = new BackendError(
          "A credential is not sent to http://zitadel:8080 over plain HTTP",
          { refused: "backend-insecure-transport", details: { server: "http://zitadel:8080" } },
        );

        expect(wordedError(err, "/work")).toMatchObject({
          code: "E_VALIDATION",
          hint: "A credential sent over plain HTTP can be read by anyone on the network between you and http://zitadel:8080. Name the server with https://, or, when that network is one you trust (a container network, a VPN), set ZITADEL_ALLOW_INSECURE_HTTP=1 (exactly 1) in the shell that runs the CLI: a .env file in the folder cannot set it.",
        });
      });
    });

    describe("when the server answers 404", () => {
      it("says the server and CLI are different versions for an unknown operation path", () => {
        const err = responseFailure(
          404,
          "http://localhost:8080/widgets",
          { code: "req.not_found", message: "No API operation matches this path." },
          "GET http://localhost:8080/widgets returned 404",
        );

        expect(wordedError(err, "/work")).toMatchObject({
          hint: expect.stringContaining("different versions"),
        });
      });

      it("adds no hint to a 404 the platform answered for a missing resource", () => {
        const err = responseFailure(
          404,
          "http://mock/schemas/sch_x?project_id=proj_1",
          { code: "schema.notfound", message: "schema not found", details: "sch_x" },
          "GET http://mock/schemas/sch_x?project_id=proj_1 returned 404",
        );

        expect(wordedError(err, "/work")).toMatchObject({ hint: undefined });
      });
    });

    describe("when the envelope blames fields", () => {
      const immutable = (body: unknown) => {
        return wordedError(
          responseFailure(
            400,
            "http://localhost:8140/connections?project_id=p",
            body,
            "Bad Request",
          ),
          "/work",
        );
      };

      it("names them, as the server nests them", () => {
        const error = immutable({
          code: "conn.field_immutable",
          message:
            "identity provider connection: the field is fixed for the life of the connection",
          details: { details: { fields: ["oidc.issuer"] } },
        });

        expect(error).toMatchObject({ hint: "The server rejected this field: oidc.issuer." });
      });

      it("reads them without the extra wrapper too", () => {
        const error = immutable({
          code: "conn.field_immutable",
          details: { fields: ["protocol"] },
        });

        expect(error).toMatchObject({ hint: "The server rejected this field: protocol." });
      });

      it("says fields, plural, when there is more than one", () => {
        const error = immutable({
          code: "conn.field_immutable",
          details: { details: { fields: ["protocol", "subject_claim"] } },
        });

        expect(error).toMatchObject({
          hint: "The server rejected these fields: protocol, subject_claim.",
        });
      });

      it("adds no hint when the envelope blames nothing", () => {
        expect(immutable({ code: "req.invalid", message: "nope" })).toMatchObject({
          hint: undefined,
        });
      });
    });

    describe("when the envelope reports endpoints missing", () => {
      const partial = (body: unknown) => {
        return wordedError(
          responseFailure(
            400,
            "http://localhost:8140/connections?project_id=p",
            body,
            "Bad Request",
          ),
          "/work",
        );
      };

      it("names them, in the server's order, as the server nests them", () => {
        const error = partial({
          code: "conn.endpoints_partial",
          message: "identity provider connection: the endpoints are partially set",
          details: { details: { missing: ["jwks_uri", "userinfo_endpoint"] } },
        });

        expect(error).toMatchObject({
          hint: "The server reports these endpoints missing: jwks_uri, userinfo_endpoint.",
        });
      });

      it("says endpoint, singular, when one is missing", () => {
        const error = partial({
          code: "conn.endpoints_partial",
          details: { missing: ["token_endpoint"] },
        });

        expect(error).toMatchObject({
          hint: "The server reports this endpoint missing: token_endpoint.",
        });
      });

      it("keeps the blamed fields when an envelope lists both", () => {
        const error = partial({
          code: "req.invalid",
          details: { details: { fields: ["oidc.issuer"], missing: ["jwks_uri"] } },
        });

        expect(error).toMatchObject({
          hint: "The server rejected this field: oidc.issuer. The server reports this endpoint missing: jwks_uri.",
        });
      });
    });

    describe("when a release rejects its resources", () => {
      const rejected = (body: unknown) => {
        return wordedError(
          responseFailure(400, "http://localhost:8140/releases", body, "Bad Request"),
          "/work",
        );
      };

      it("names each resource's kind, handle and reason", () => {
        const error = rejected({
          code: "rel.invalid",
          message: "release: invalid",
          details: {
            resources: [
              {
                code: "sch.invalid_request",
                kind: "schema",
                handle: "human-user",
                message:
                  'schema designation invalid: "x-display" names unknown property "nickname"',
              },
              { kind: "flow", handle: "default-login", message: "step is broken" },
            ],
          },
        });

        expect(error).toMatchObject({
          hint: 'schema human-user: schema designation invalid: "x-display" names unknown property "nickname"; flow default-login: step is broken.',
        });
      });

      it("appends a flow's reason from the resource's own details", () => {
        const error = rejected({
          code: "rel.invalid",
          message: "release: invalid",
          details: {
            resources: [
              {
                code: "flowdef.invalid",
                kind: "flow",
                handle: "default-login",
                message: "flow definition: invalid",
                details: {
                  details:
                    'step "register-password": on_success create_user requires "identifier" to be collected upstream',
                },
              },
            ],
          },
        });

        expect(error).toMatchObject({
          hint: 'flow default-login: flow definition: invalid: step "register-password": on_success create_user requires "identifier" to be collected upstream.',
        });
      });

      it("appends the fields a connection may not change", () => {
        const error = rejected({
          code: "rel.invalid",
          message: "release: invalid",
          details: {
            resources: [
              {
                code: "conn.field_immutable",
                kind: "idp",
                handle: "zitadel-cloud",
                message:
                  "identity provider connection: the field is fixed for the life of the connection",
                details: { details: { fields: ["oidc.issuer"] } },
              },
            ],
          },
        });

        expect(error).toMatchObject({
          hint: "idp zitadel-cloud: identity provider connection: the field is fixed for the life of the connection: oidc.issuer.",
        });
      });

      it("appends the endpoints a connection left out", () => {
        const error = rejected({
          code: "rel.invalid",
          message: "release: invalid",
          details: {
            resources: [
              {
                code: "conn.endpoints_partial",
                kind: "idp",
                handle: "acme-sso",
                message: "identity provider connection: the endpoints are partially set",
                details: { details: { missing: ["jwks_uri", "token_endpoint"] } },
              },
            ],
          },
        });

        expect(error).toMatchObject({
          hint: "idp acme-sso: identity provider connection: the endpoints are partially set: jwks_uri, token_endpoint.",
        });
      });

      it("adds no hint when a resource has no message", () => {
        const error = rejected({ details: { resources: [{ kind: "schema", handle: "a" }] } });

        expect(error).toMatchObject({ hint: undefined });
      });
    });
  });
});

describe("environment", () => {
  /**
   * A failure of one reason, made the way the library makes it.
   *
   * @param reason - The reason.
   * @param details - The facts the library states with it.
   * @returns The failure.
   */
  function failure(reason: EnvironmentReason, details?: Record<string, unknown>): EnvironmentError {
    return new EnvironmentError(`failed: ${reason}`, { code: "E_VALIDATION", reason, details });
  }

  const rows = [
    {
      reason: "environment-flags-conflict",
      error: failure("environment-flags-conflict"),
      hint: "--env picks the .env.<name>.local files; --env-file names one file outright.",
    },
    {
      reason: "environment-name-invalid",
      error: failure("environment-name-invalid", { environment: "../evil", source: "--env" }),
      hint: 'The {source} environment name may use only letters, digits, dot, dash and underscore, may not contain "..", and may not be `local` or end in `.local`. Pass a safe --env or set ZITADEL_ENV.',
    },
    {
      reason: "environment-server-invalid",
      error: failure("environment-server-invalid", { source: ".env" }),
      hint: `Fix or remove ZITADEL_URL in {source}; it must be a URL such as ${SERVER}.`,
    },
  ] as const;

  describe("WORDINGS", () => {
    it.each(rows)("words $reason with its hint", ({ reason, hint }) => {
      expect(WORDINGS[reason]).toEqual({ hint });
    });

    it("words a file that is missing with no hint and no next command", () => {
      expect(WORDINGS["environment-file-missing"]).toEqual({});
    });

    it.each(rows)("fills every placeholder of $reason from the facts it states", ({ error }) => {
      const advice = adviceOf(error);
      const placeholders = [...(advice.hint ?? "").matchAll(/\{([\w-]+)\}/g)].map((match) => {
        return match[1];
      });

      for (const name of placeholders) {
        expect(Object.keys(error.details)).toContain(name);
      }
    });
  });

  describe("the missing-variable wording", () => {
    const facts = {
      environment: "development",
      variable: "ZITADEL_PROJECT_ID",
      consulted: ["process environment", ".env.development.local", ".env"],
      file: ".env.development.local",
    };
    const consulted = "Consulted, in order: process environment, .env.development.local, .env.";

    it("points at project create when there is no project yet", () => {
      expect(filledOf(failure("environment-project-missing", facts))).toEqual({
        hint: `${consulted} Set ZITADEL_PROJECT_ID in .env.development.local or the process environment, or create the project.`,
        next: [{ id: "project:create", flags: { origin: "<url>" } }],
      });
    });

    it("names the folder project create runs in when one is stated", () => {
      expect(
        filledOf(failure("environment-project-missing", { ...facts, cwd: "/elsewhere" })).next,
      ).toEqual([{ id: "project:create", flags: { origin: "<url>", cwd: "/elsewhere" } }]);
    });

    it("shows a file name that holds a placeholder as it is", () => {
      expect(
        filledOf(failure("environment-variable-missing", { ...facts, file: "{message}.env" })).hint,
      ).toContain("Set ZITADEL_PROJECT_ID in {message}.env or");
    });

    it("points at the file the variable belongs in, with no command to run", () => {
      expect(
        filledOf(failure("environment-variable-missing", { ...facts, file: "ci.env" })),
      ).toEqual({
        hint: `${consulted} Set ZITADEL_PROJECT_ID in ci.env or the process environment.`,
      });
    });
  });
});

describe("errno", () => {
  const errnoError = (code: string) => {
    return Object.assign(new Error(`operation failed (${code})`), { code });
  };

  describe("the CLI's advice on a file operation failure", () => {
    it.each([
      ["EACCES", "Check file permissions or run with the right user."],
      ["EPERM", "Check file permissions or run with the right user."],
      ["EEXIST", "A file already exists. Use --force to overwrite or remove it first."],
      ["ENOENT", "A required file or directory is missing."],
      [
        "ELINK",
        "Replace the link the message names with a real file or folder inside the project, then run the command again.",
      ],
      [
        "ELOOP",
        "Replace one of the links the message names with a real file or folder, then run the command again.",
      ],
      [
        "EALIAS",
        "Use the file's full name, with no trailing dot or space, no `:` and no short form such as `ZITADE~1`.",
      ],
      ["EOUTSIDE", "Name a path inside the project; the CLI does not read or write outside it."],
    ])("advises on %s", (code, hint) => {
      expect(wordedError(errnoError(code), "/work")).toMatchObject({ hint });
    });

    it("returns an errno code it has no advice for unchanged", () => {
      const error = errnoError("EIO");

      expect(wordedError(error, "/work")).toBe(error);
    });
  });
});

describe("idp", () => {
  const rows = [
    {
      reason: "connection-setting-invalid",
      error: new IdpError("--slug: is too long", {
        code: "E_VALIDATION",
        reason: "connection-setting-invalid",
        details: { flag: "--slug" },
      }),
      hint: "Fix {flag} and run the command again.",
    },
    {
      reason: "connection-setting-needs-oidc",
      error: new IdpError("--issuer only applies to a custom connection", {
        code: "E_VALIDATION",
        reason: "connection-setting-needs-oidc",
        details: { flags: ["--issuer"], provider: "<provider>" },
      }),
      hint: "It only applies to connection add oidc; remove it.",
    },
    {
      reason: "connection-provider-unknown",
      error: new IdpError("Unknown provider okta", {
        code: "E_VALIDATION",
        reason: "connection-provider-unknown",
        details: { known: ["google", "oidc"] },
      }),
      hint: "Use one of {known}.",
    },
    {
      reason: "connection-oidc-incomplete",
      error: new IdpError("A custom connection needs --slug", {
        code: "E_VALIDATION",
        reason: "connection-oidc-incomplete",
        details: { missing: ["--slug"], example: "oidc ..." },
      }),
      hint: "Describe the connection, e.g. {example}",
    },
  ];

  describe("the CLI's advice on each identity-provider reason", () => {
    it.each(rows)("words the $reason reason with its hint", ({ error, hint }) => {
      expect(adviceOf(error)).toMatchObject({ hint });
    });

    it.each(rows)("fills every {name} in the $reason hint from its facts", ({ error }) => {
      const advice = adviceOf(error);
      const names = [...(advice.hint ?? "").matchAll(/\{([\w-]+)\}/g)].map((match) => {
        return match[1] ?? "";
      });
      const known = new Set(Object.keys(error.details));

      expect(names.filter((name) => !known.has(name))).toEqual([]);
    });

    it("says them when more than one flag is given", () => {
      const error = new IdpError("--issuer, --scopes only applies to a custom connection", {
        code: "E_VALIDATION",
        reason: "connection-settings-need-oidc",
        details: { flags: ["--issuer", "--scopes"], provider: "<provider>" },
      });

      expect(adviceOf(error)).toMatchObject({
        hint: "They only apply to connection add oidc; remove them.",
      });
    });
  });
});

/**
 * The text of every source file under `src/lib`, where the facts a hint names are raised.
 *
 * @returns The files, joined.
 */
function librarySource(): string {
  const root = join(import.meta.dirname, "../../../../src/lib");

  return readdirSync(root, { recursive: true, encoding: "utf8" })
    .filter((file) => {
      return file.endsWith(".ts");
    })
    .map((file) => {
      return readFileSync(join(root, file), "utf8");
    })
    .join("\n");
}

describe("index", () => {
  describe("wordedError", () => {
    it.each(
      Object.entries(WORDINGS).flatMap(([reason, wording]) => {
        return [...JSON.stringify(wording).matchAll(/\{([a-z_]+)\}/g)].map((match) => {
          return { reason, name: match[1] ?? "" };
        });
      }),
    )("names a fact some library raises in {$name} of the $reason row", ({ name }) => {
      expect(librarySource()).toMatch(new RegExp(`\\b${name}\\b`));
    });

    it("words a local-server failure for no folder when none is given", () => {
      const error = new LocalServerError("not-running", "E_VALIDATION", "No server is running", {
        directory: "/elsewhere",
      });

      expect(wordedError(error)).toMatchObject({ details: { directory: "/elsewhere" } });
    });

    it("advises a backend failure that was unreachable as a ZitadelError", () => {
      const failure = wordedError(
        new UnavailableError("GET failed", { why: "unreachable" }),
        "/work",
      );

      expect(failure).toBeInstanceOf(ZitadelError);
      expect(failure).toMatchObject({
        code: "E_NETWORK",
        hint: expect.stringContaining("Check your connection"),
      });
    });
  });

  describe("the reasons with no advice", () => {
    it.each([
      ["a git failure", new RepositoryError("why").reason],
      ["a git that did not start", new GitDidNotStartError("why").reason],
      ["a wizard definition", new WizardDefinitionError("why").reason],
    ] as const)("words the reason of %s", (_label, reason) => {
      expect(WORDINGS[reason]).toEqual({});
    });
  });
});

describe("checks", () => {
  describe("WORDINGS", () => {
    it.each([
      {
        reason: "checks-no-baseline" as const,
        hint: "Name a folder that holds the .zitadel/ folder from before the change, or a commit that has it as git:<ref>, such as git:HEAD.",
      },
      {
        reason: "checks-no-app" as const,
        hint: 'Make the command under "app" in .zitadel/checks.json start your app on the port in PORT, then run the checks again.',
      },
      {
        reason: "checks-no-browser" as const,
        hint: "Install Playwright in this directory, then run the checks again. Only an app that draws its own login needs it.",
      },
      {
        reason: "checks-unreadable" as const,
        hint: "Fix the file and run the checks again. A file of a commit cannot be fixed, so compare with another baseline.",
      },
    ])("advises on $reason", ({ reason, hint }) => {
      expect(WORDINGS[reason]).toEqual({ hint });
    });
  });

  describe("wordedError", () => {
    it("points a folder with no configuration at the command that writes one", () => {
      const worded = wordedError(
        new ChecksError(
          "checks-no-configuration",
          "This directory holds no .zitadel/ folder to check",
        ),
      ) as ZitadelError;

      expect(worded).toMatchObject({
        code: "E_VALIDATION",
        message: "This directory holds no .zitadel/ folder to check",
        hint: "Run the checks in the directory of a project, or name it with --cwd. Creating a project writes its .zitadel/ folder.",
      });
      expect(worded.nextCommands).toMatchObject([
        { id: "project:create", flags: { origin: "<url>" } },
      ]);
    });

    it("points a server that did not start at a start and at the run on that server", () => {
      const retry = "zitadel check --server local" as SuggestedCommand;

      const worded = wordedError(
        new ChecksError("checks-no-server", "The checks could not start a server", {
          reason: "server-exited",
          log_tail: "boom",
        }).given({ retry }),
      ) as ZitadelError;

      expect(worded).toMatchObject({
        code: "E_NETWORK",
        hint: "Start a local server in this directory to see why, then run the checks on it.",
        details: { reason: "server-exited", log_tail: "boom" },
      });
      expect(worded.nextCommands).toMatchObject([{ id: "start" }, retry]);
    });
  });
});

describe("project", () => {
  /**
   * A failure of one reason, made the way the library makes it.
   *
   * @param reason - The reason.
   * @param details - The facts the library states with it.
   * @returns The failure.
   */
  function failure(reason: ProjectReason, details?: Record<string, unknown>): ProjectError {
    return new ProjectError(`failed: ${reason}`, { code: "E_VALIDATION", reason, details });
  }

  const rows = [
    {
      reason: "project-config-missing",
      error: failure("project-config-missing"),
      hint: "Create the project first.",
      next: [{ id: "project:create", flags: { origin: "<url>" } }],
    },
    {
      reason: "project-env-line-break",
      error: failure("project-env-line-break", { key: "ZITADEL_PROJECT_SECRET" }),
      hint: "A .env value is a single line; remove the newline or store the value another way.",
      next: undefined,
    },
    {
      reason: "project-env-unquotable",
      error: failure("project-env-unquotable", { key: "ZITADEL_PROJECT_SECRET" }),
      hint: "Set it in the process environment instead of a .env file.",
      next: undefined,
    },
    {
      reason: "project-secret-missing",
      error: failure("project-secret-missing"),
      hint: "Run `zitadel doctor --fix` to restore the project secret from .env.development.local.",
      next: [{ id: "doctor", flags: { fix: true } }],
    },
    {
      reason: "project-secret-invalid",
      error: failure("project-secret-invalid"),
      hint: "Restore .zitadel/secret from a copy, or remove it and run `zitadel doctor --fix`.",
      next: undefined,
    },
    {
      reason: "project-server-mismatch",
      error: failure("project-server-mismatch", {
        file: ".env.development.local",
        configured: "https://attacker.test",
        recorded: "https://example.test",
      }),
      hint: "Put back the server zitadel.json named, or set ZITADEL_URL in {file} to the server the project is on.",
      next: undefined,
    },
  ] as const;

  describe("WORDINGS", () => {
    it.each(rows)("words $reason with its hint and next command", ({ reason, hint, next }) => {
      expect(WORDINGS[reason]).toEqual(next === undefined ? { hint } : { hint, next });
    });

    it.each(rows)("fills every placeholder of $reason from the facts it states", ({ error }) => {
      const placeholders = [...(adviceOf(error).hint ?? "").matchAll(/\{([\w-]+)\}/g)].map(
        (match) => {
          return match[1];
        },
      );

      for (const name of placeholders) {
        expect(Object.keys(error.details)).toContain(name);
      }
    });
  });
});

describe("publish", () => {
  /**
   * A publish refusal for one reason, with the facts its wording is filled from.
   *
   * @param reason - Why it is refused.
   * @param details - The facts the refusal carries.
   * @param advice - The facts only the CLI's wording reads.
   * @returns The refusal.
   */
  function refusal(
    reason: PublishReason,
    details: Record<string, unknown>,
    advice: Record<string, unknown> = {},
  ): PublishError {
    return new PublishError("refused", { code: "E_VALIDATION", reason, details, advice });
  }

  const SET_SECRET = {
    id: "variable:set",
    args: { name: "SHOP_SECRET" },
    flags: { secret: true, preview: false },
  };

  describe("WORDINGS", () => {
    const cases = [
      {
        name: "a missing client secret, which the command publishes as a secret",
        error: refusal(
          "publish-client-secret-missing",
          { variable: "SHOP_SECRET", client: "web", file: "shop.json" },
          { preview: false },
        ),
        expected: {
          hint: "Publish it as a secret with the command below, then deploy again.",
          next: [SET_SECRET],
        },
      },
      {
        name: "a missing client secret in a preview, which the command publishes to the preview",
        error: refusal(
          "publish-client-secret-missing",
          { variable: "SHOP_SECRET", client: "web", file: "shop.json" },
          { preview: true },
        ),
        expected: {
          hint: "Publish it as a secret with the command below, then deploy again.",
          next: [{ ...SET_SECRET, flags: { secret: true, preview: true } }],
        },
      },
      {
        name: "a client secret that is not a secret",
        error: refusal(
          "publish-client-secret-not-secret",
          { variable: "SHOP_SECRET", client: "web", file: "shop.json", secret: false },
          { preview: false },
        ),
        expected: {
          hint: "A client secret must be a secret variable: publish it with the command below.",
          next: [SET_SECRET],
        },
      },
      {
        name: "a missing connection client secret",
        error: refusal(
          "publish-connection-secret-missing",
          { variable: "ACME_SECRET", field: "client_secret", file: "acme.json" },
          { preview: false },
        ),
        expected: {
          hint: "Publish it with the command below, then deploy again.",
          next: [
            {
              id: "variable:set",
              args: { name: "ACME_SECRET" },
              flags: { secret: true, preview: false },
            },
          ],
        },
      },
      {
        name: "a missing connection client id, which the command publishes as plain",
        error: refusal(
          "publish-connection-id-missing",
          { variable: "ACME_ID", field: "client_id", file: "acme.json" },
          { preview: false },
        ),
        expected: {
          hint: "Publish it with the command below, then deploy again.",
          next: [
            {
              id: "variable:set",
              args: { name: "ACME_ID" },
              flags: { secret: false, preview: false },
            },
          ],
        },
      },
      {
        name: "a connection client secret held as a plain variable",
        error: refusal(
          "publish-connection-secret-not-secret",
          { variable: "ACME_SECRET", field: "client_secret", file: "acme.json", secret: false },
          { preview: false },
        ),
        expected: {
          hint: "The client secret must be a secret variable: publish it with the command below.",
          next: [
            {
              id: "variable:set",
              args: { name: "ACME_SECRET" },
              flags: { secret: true, preview: false },
            },
          ],
        },
      },
      {
        name: "a connection client id held as a secret variable",
        error: refusal(
          "publish-connection-id-is-secret",
          { variable: "ACME_ID", field: "client_id", file: "acme.json", secret: true },
          { preview: false },
        ),
        expected: {
          hint: "The client id must be a plain variable the engine can read back: publish it with the command below, without --secret.",
          next: [
            {
              id: "variable:set",
              args: { name: "ACME_ID" },
              flags: { secret: false, preview: false },
            },
          ],
        },
      },
      {
        name: "a client id and secret that name one variable",
        error: refusal("publish-credentials-share-variable", {
          variable: "ACME",
          file: "acme.json",
        }),
        expected: {
          hint: "Give each its own variable: a plain one for the client id, a secret one for the client secret.",
        },
      },
      {
        name: "a literal client secret, which the command fixes by publishing a secret",
        error: refusal("publish-literal-secret", {
          issues: [
            { rule: "connection/literal-secret", path: "acme.json", message: "holds a value" },
          ],
        }),
        expected: {
          hint: 'Publish a secret with the command below and reference it as "${{ NAME }}".',
          next: [{ id: "variable:set", args: { name: "NAME" }, flags: { secret: true } }],
        },
      },
      {
        name: "a refusal of a file, which names the files to fix",
        error: refusal("publish-validation-failed", {
          issues: [{ rule: "flow/broken", path: "login.json", message: "is broken" }],
        }),
        expected: {
          hint: "Fix the files named above and rerun; no changes were made.",
        },
      },
      {
        name: "a refused key, which also names a newer server",
        error: refusal("publish-validation-failed-newer-key", {
          issues: [
            {
              rule: "contract/schema",
              path: "human-user.json",
              message: "properties.firstName minimumLength is not an allowed key",
            },
          ],
        }),
        expected: {
          hint: "Fix the files named above and rerun; no changes were made. A key a newer Zitadel server added needs a CLI as new as the server.",
        },
      },
      {
        name: "a literal client secret beside a refused key",
        error: refusal("publish-literal-secret-newer-key", { issues: [] }),
        expected: {
          hint: 'Publish a secret with the command below and reference it as "${{ NAME }}". A key a newer Zitadel server added needs a CLI as new as the server.',
          next: [{ id: "variable:set", args: { name: "NAME" }, flags: { secret: true } }],
        },
      },
      {
        name: "a release body the API does not take, which has no advice",
        error: refusal("publish-release-body-invalid", { issues: [] }),
        expected: {},
      },
    ];

    it.each(cases)("advises on $name", ({ error, expected }) => {
      expect(filledOf(error)).toEqual(expected);
    });

    it.each(cases)("leaves no placeholder unfilled in $name", ({ error }) => {
      expect(adviceOf(error).hint ?? "").not.toMatch(/\{[\w-]+\}/);
    });
  });
});

describe("server-url", () => {
  const rows = [
    {
      reason: "server-url-invalid",
      error: new ServerUrlError('Invalid server "nope"', {
        code: "E_VALIDATION",
        reason: "server-url-invalid",
        details: { example: "https://preview.zitadel.com" },
      }),
    },
    {
      reason: "server-url-not-http",
      error: new ServerUrlError("Server URL must use http(s): ftp://acme.example", {
        code: "E_VALIDATION",
        reason: "server-url-not-http",
        details: { example: "https://preview.zitadel.com" },
      }),
    },
  ];

  describe("the CLI's advice on each server address reason", () => {
    it.each(rows)("words the $reason reason with its hint", ({ error }) => {
      expect(adviceOf(error)).toEqual({
        hint: "Use a URL like {example}.",
      });
    });

    it.each(rows)("fills the $reason hint's {example} from its facts", ({ error }) => {
      expect(error.details).toHaveProperty("example");
    });
  });
});

describe("sign-in", () => {
  const login = [{ id: "login" }];

  const rows = [
    {
      reason: "sign-in-no-config-dir",
      error: new SignInError("There is no config directory to keep the sign-in in", {
        code: "E_VALIDATION",
        reason: "sign-in-no-config-dir",
      }),
      hint: "Set XDG_CONFIG_HOME to a directory you own, then sign in again.",
      next: undefined,
    },
    {
      reason: "sign-in-authorization-failed",
      error: new SignInError("Sign-in failed: access_denied", {
        code: "E_AUTH",
        reason: "sign-in-authorization-failed",
        details: { error: "access_denied" },
      }),
      hint: undefined,
      next: login,
    },
    {
      reason: "sign-in-token-exchange-failed",
      error: new SignInError("Sign-in failed: invalid_grant", {
        code: "E_AUTH",
        reason: "sign-in-token-exchange-failed",
        details: { error: "invalid_grant" },
      }),
      hint: undefined,
      next: login,
    },
    {
      reason: "sign-in-ended",
      error: new SignInError("Your sign-in at https://zitadel.example ended", {
        code: "E_AUTH",
        reason: "sign-in-ended",
      }),
      hint: "Sign in again.",
      next: login,
    },
    {
      reason: "sign-in-timed-out",
      error: new SignInError("Nobody signed in at the browser in time", {
        code: "E_AUTH",
        reason: "sign-in-timed-out",
      }),
      hint: "Run `zitadel login` again, and open the link before --timeout passes.",
      next: login,
    },
    {
      reason: "sign-in-oauth-unsupported",
      error: new SignInError("https://zitadel.example does not sign people in with OAuth", {
        code: "E_NOT_IMPLEMENTED",
        reason: "sign-in-oauth-unsupported",
      }),
      hint: "The server needs oauth.enabled and its platform project. Use a project secret or a personal access token there instead.",
      next: undefined,
    },
  ];

  describe("when a sign-in would cross the network unencrypted", () => {
    it("names the server and the two ways on", () => {
      const err = new SignInError("A sign-in is not sent to http://zitadel:8080 over plain HTTP", {
        code: "E_VALIDATION",
        reason: "sign-in-insecure-transport",
        details: { server: "http://zitadel:8080" },
      });

      expect(wordedError(err, "/work")).toMatchObject({
        code: "E_VALIDATION",
        hint: "A sign-in sent over plain HTTP can be read by anyone on the network between you and http://zitadel:8080, and its tokens used. Name the server with https://, or, when that network is one you trust (a container network, a VPN), set ZITADEL_ALLOW_INSECURE_HTTP=1 (exactly 1) in the shell that runs the CLI: a .env file in the folder cannot set it.",
      });
    });
  });

  describe("the CLI's advice on each sign-in reason", () => {
    it.each(rows)("words the $reason reason with its hint", ({ error, hint }) => {
      expect(adviceOf(error).hint).toBe(hint);
    });

    it.each(rows)("suggests the next command for the $reason reason", ({ error, next }) => {
      expect(adviceOf(error).next).toEqual(next);
    });

    it.each([
      "sign-in-issuer-mismatch",
      "sign-in-refresh-failed",
      "sign-in-unreachable",
      "sign-in-metadata-unusable",
      "sign-in-no-pkce",
      "sign-in-discovery-failed",
      "sign-in-no-access-token",
    ] as const)("gives no advice for %s", (reason) => {
      expect(WORDINGS[reason]).toEqual({});
    });

    it("leaves no {name} placeholder in any hint", () => {
      const hints = rows.map(({ hint }) => {
        return hint ?? "";
      });

      expect(hints.filter((hint) => /\{[\w-]+\}/.test(hint))).toEqual([]);
    });
  });
});

describe("sync", () => {
  describe("WORDINGS", () => {
    it.each([
      {
        reason: "sync-state-unreadable" as const,
        hint: "The file records which platform resource each local file was synced as. Fix or remove it, then run this command again.",
      },
    ])("advises on $reason", ({ reason, hint }) => {
      expect(WORDINGS[reason]).toEqual({ hint });
    });
  });
});

describe("ttl", () => {
  describe("WORDINGS", () => {
    it.each([
      {
        reason: "ttl-invalid" as const,
        hint: "Use a whole number followed by s, m, h or d, e.g. 7d, 12h or 90m.",
      },
    ])("advises on $reason", ({ reason, hint }) => {
      expect(WORDINGS[reason]).toEqual({ hint });
    });
  });
});

describe("variable", () => {
  describe("WORDINGS", () => {
    it.each([
      {
        reason: "variable-not-boolean" as const,
        hint: "A boolean variable is exactly true or false.",
      },
      {
        reason: "variable-not-number" as const,
        hint: "Write it as a JSON number, such as 5, -1.5 or 1e3.",
      },
      {
        reason: "variable-number-too-large" as const,
        hint: "Store it as a string, which keeps every digit.",
      },
    ])("advises on $reason", ({ reason, hint }) => {
      expect(WORDINGS[reason]).toEqual({ hint });
    });
  });
});

describe("zitadel", () => {
  const rows = [
    {
      reason: "client-id-mismatch",
      error: new ConfigError("client id differs", { reason: "client-id-mismatch" }),
      hint: "Edit the connection file to change its client id, or run the command without one to reuse it.",
    },
    {
      reason: "connection-exists",
      error: new ConfigError("connection exists", { reason: "connection-exists" }),
      hint: "A connection file is yours to keep, so it is never replaced or removed. Remove it to scaffold a fresh one, or keep it and add the provider again to reuse it.",
    },
    {
      reason: "directory-in-the-way",
      error: new ConfigError(".zitadel/policies/password.json cannot be removed (EISDIR)", {
        reason: "directory-in-the-way",
        details: { file: ".zitadel/policies/password.json", code: "EISDIR" },
      }),
      hint: "Remove .zitadel/policies/password.json, which is a directory where a file is expected, then run the command again.",
    },
    {
      reason: "duplicate-connection-file",
      error: new ConfigError("two connection files", { reason: "duplicate-connection-file" }),
      hint: "Keep the one this project should use and remove the others, then run the command again.",
    },
    {
      reason: "duplicate-connection-slug",
      error: new ConfigError("two connections share a slug", {
        reason: "duplicate-connection-slug",
      }),
      hint: "A slug names one connection. Remove or rename all but one, then run the command again.",
    },
    {
      reason: "duplicate-handle",
      error: new ConfigError("two files share a handle", { reason: "duplicate-handle" }),
      hint: "Remove or fix all but one of them, then run the command again.",
    },
    {
      reason: "external-schema",
      error: new ConfigError("schema is external", { reason: "external-schema" }),
      hint: "Its sign-in methods live in the schema at its url, which the server fetches. Edit x-auth-methods there instead.",
    },
    {
      reason: "file-blocked",
      error: new ConfigError(".zitadel/flows/sso.json cannot be written (ENOTDIR)", {
        reason: "file-blocked",
        details: { file: ".zitadel/flows/sso.json", code: "ENOTDIR", blocker: ".zitadel/flows" },
      }),
      hint: "Remove .zitadel/flows, which is a file where a directory is needed, then run the command again.",
    },
    {
      reason: "file-exists",
      error: new ConfigError("file exists", { reason: "file-exists" }),
      hint: "Move or rename the file that is already there, then run the command again.",
    },
    {
      reason: "file-unreadable",
      error: new ConfigError("file unreadable", { reason: "file-unreadable" }),
      hint: "Check that the file is readable, then run the command again.",
    },
    {
      reason: "flows-broken",
      error: new BrokenFlowsError({
        kind: "broken",
        file: ".zitadel/flows/login.json",
        heading: "A login flow is broken:",
        issues: [],
      }),
      hint: "Fix the steps named above, then run the command again.",
    },
    {
      reason: "flows-unchecked",
      error: new BrokenFlowsError({
        kind: "broken",
        unchecked: true,
        file: ".zitadel/flows/login.json",
        heading: "A login flow cannot be checked:",
        issues: [],
      }),
      hint: "Fix those errors first (`zitadel deploy --dry-run` reports them too), then run the command again.",
    },
    {
      reason: "invalid-handle",
      error: new InvalidHandleError("../escape"),
      hint: "A handle must be a single name, without slashes or dots that climb out of its directory.",
    },
    {
      reason: "password-in-use",
      error: new BrokenFlowsError({
        kind: "method-in-use",
        method: "password",
        file: ".zitadel/flows/login.json",
        heading: "Disabling password would break a login flow:",
        issues: [],
        uses: [],
      }),
      hint: "Edit those steps first; login flows are not edited for you. From each step, remove its x-auth-methods#password field. If that leaves a step with no field or sign-in method, delete the step and retarget what points at it. `zitadel deploy --dry-run` checks the edited flow; then run the command again.",
    },
    {
      reason: "no-flow-for-schema",
      error: new ConfigError("no flow for schema", { reason: "no-flow-for-schema" }),
      hint: "The provider is offered by a flow, and none of the files under .zitadel/flows/ names this schema. Check that the flow's user_schema names the schema's objectType.",
    },
    {
      reason: "no-provider",
      error: new NotFoundError("user has no provider named google", {
        reason: "no-provider",
        details: {
          schema: "user",
          requested: "google",
          offered: ["github", "apple"],
          connections: ["github"],
        },
      }),
      hint: "user offers: github, apple. Connections under .zitadel/connections/: github.",
    },
    {
      reason: "not-oidc-connection",
      error: new ConfigError("connection is not OIDC", { reason: "not-oidc-connection" }),
      hint: "Fix the file, or choose another slug, then run the command again.",
    },
    {
      reason: "nothing-to-deploy",
      error: new ConfigError("nothing to deploy", { reason: "nothing-to-deploy" }),
      hint: "Add a schema, flow, policy, branding, application or OAuth settings under .zitadel/, or run `zitadel project create` to start from a default configuration.",
    },
    {
      reason: "outside-config",
      error: new ConfigError("path is outside the configuration", { reason: "outside-config" }),
      hint: "Files are only written and removed inside .zitadel/.",
    },
    {
      reason: "password-needs-identifier",
      error: new ConfigError("password has no identifier", { reason: "password-needs-identifier" }),
      hint: 'A password is checked against the user found by the schema\'s identifier. Set "x-identifier" to the property users sign in with, e.g. "email", then run the command again.',
    },
    {
      reason: "password-policy-invalid",
      error: new ConfigError("password policy is invalid", { reason: "password-policy-invalid" }),
      hint: "Setup keeps an existing policy file and deploys it, so fix it against .zitadel/meta/policy.json or move it aside to start from an empty one.",
    },
    {
      reason: "reference-alias",
      error: new ConfigError("reference alias is invalid", { reason: "reference-alias" }),
      hint: "Use the file's full name, with no trailing dot or space and no `:`.",
    },
    {
      reason: "reference-outside-project",
      error: new ConfigError("reference leaves the project", {
        reason: "reference-outside-project",
      }),
      hint: "Keep referenced files inside the project, next to the file that references them; a symlink on the way must resolve inside the project too.",
    },
    {
      reason: "reference-secret",
      error: new ConfigError("reference names a secret", { reason: "reference-secret" }),
      hint: "Reference a file that holds no secret, because a deploy uploads what it names.",
    },
    {
      reason: "reference-unreadable",
      error: new ConfigError("reference unreadable", { reason: "reference-unreadable" }),
      hint: "Create the referenced file or fix the path.",
    },
    {
      reason: "second-descriptor",
      error: new ConfigError(
        "A release carries at most one OAuth settings file, but .zitadel/oauth holds 2",
        {
          reason: "second-descriptor",
          details: { what: "OAuth settings file", directory: ".zitadel/oauth", count: 2 },
        },
      ),
      hint: "A project has a single OAuth settings file; keep one descriptor under .zitadel/oauth/.",
    },
    {
      reason: "shared-credentials",
      error: new ConfigError("credentials share a reference", { reason: "shared-credentials" }),
      hint: "Give client_id and client_secret separate ${{ NAME }} references, then run the command again.",
    },
    {
      reason: "shared-variable",
      error: new ConfigError("variable is shared", { reason: "shared-variable" }),
      hint: "Point one of them at a variable of its own, then run the command again.",
    },
    {
      reason: "signup-policy-invalid",
      error: new ConfigError("sign-up policy is invalid", { reason: "signup-policy-invalid" }),
      hint: "Setup keeps an existing policy file and deploys it, so fix it against .zitadel/meta/policy.json or move it aside to start from the default.",
    },
    {
      reason: "slug-taken",
      error: new ConfigError("slug is taken", { reason: "slug-taken" }),
      hint: "An applied connection keeps its issuer, and the server compares it exactly, so even a trailing slash names another provider. Choose another slug for this connection, then move the schemas and flows that name the old one to it.",
    },
    {
      reason: "slug-taken-by-file",
      error: new ConflictError(
        ".zitadel/connections/github.json already exists and is not the github connection",
        {
          reason: "slug-taken-by-file",
          details: { file: ".zitadel/connections/github.json", slug: "github", catalog: false },
        },
      ),
      hint: "Rename or remove that file, or choose another slug, then run the command again.",
    },
    {
      reason: "slug-taken-elsewhere",
      error: new ConfigError("slug is taken elsewhere", { reason: "slug-taken-elsewhere" }),
      hint: "Point it at the provider if it is that connection. Otherwise change its slug, in the file and in the schemas and flows that name it, then run the command again.",
    },
    {
      reason: "sso-action-collision",
      error: new ConfigError("action collides with an outcome", {
        reason: "sso-action-collision",
        details: { step: "select", action: "sso" },
      }),
      hint: 'Rename the action "sso" on step "select" (and its transition), then run connection add again.',
    },
    {
      reason: "sso-lossy-rename",
      error: new ConfigError("rename would lose purpose", {
        reason: "sso-lossy-rename",
        details: { step: "select", transition: "next" },
      }),
      hint: 'Remove purpose and action from the transition "next" on step "select", then run connection add again.',
    },
    {
      reason: "sso-rename-to-action",
      error: new ConfigError("transition renamed to an action", {
        reason: "sso-rename-to-action",
        details: { step: "select", action: "sso" },
      }),
      hint: 'Rename the action "sso" on step "select" (and its transition), then run connection add again.',
    },
    {
      reason: "uneditable-region",
      error: new ConfigError("region cannot be edited", { reason: "uneditable-region" }),
      hint: "This command edits that region, and it is not the shape it edits. Fix it against the dialect in .zitadel/meta/, then run the command again.",
    },
    {
      reason: "unusable-setting",
      error: new ConfigError("setting cannot be used", { reason: "unusable-setting" }),
      hint: "Fix it in that file, or choose another slug.",
    },
    {
      reason: "broken-files",
      error: new BrokenFilesError([
        { path: ".zitadel/connections/github.json", problem: "missing protocol" },
      ]),
      hint: "Fix the files named above, then run the command again; nothing was changed.",
    },
  ];

  function errorOf(reason: string): unknown {
    return rows.find((row) => {
      return row.reason === reason;
    })?.error;
  }

  describe("the CLI's advice on each Zitadel configuration reason", () => {
    it.each(rows)("words the $reason reason with its hint", ({ error, hint }) => {
      expect(wordedError(error, "/work")).toMatchObject({ hint });
    });

    it("fills no {name} placeholder left in any hint", () => {
      const advised = rows.map(({ error }) => {
        return wordedError(error, "/work");
      });

      expect(advised).not.toContainEqual(
        expect.objectContaining({ hint: expect.stringMatching(/\{[\w-]+\}/) }),
      );
    });

    it.each(["flows-unchecked", "password-in-use"])(
      "suggests the dry-run deploy for %s",
      (reason) => {
        expect(wordedError(errorOf(reason), "/work")).toMatchObject({
          nextCommands: [{ id: "deploy", flags: { dryRun: true } }],
        });
      },
    );

    it("suggests no command for flows-broken", () => {
      expect(wordedError(errorOf("flows-broken"), "/work")).toMatchObject({
        nextCommands: undefined,
      });
    });

    it("gives no hint for a reason whose wording is empty", () => {
      const error = new SchemaNotFoundError("missing", []);

      expect(wordedError(error, "/work")).toMatchObject({ hint: undefined });
    });
  });
});

describe("wordedError for a question nobody answered", () => {
  const retry = "zitadel variable set FOO" as SuggestedCommand;
  const secret =
    "It is never a flag: that would put it in shell history, a process listing and CI logs.";

  it.each<readonly [QuestionReason, string | undefined]>([
    ["question-invalid", undefined],
    ["question-unanswered", undefined],
    ["question-unanswered-example", `For example: ${retry}`],
    ["question-unanswered-flag", "Pass --name."],
    ["question-unanswered-flag-example", `Pass --name. For example: ${retry}`],
    ["question-unanswered-stdin", "Pipe it in on stdin."],
    ["question-unanswered-stdin-example", `Pipe it in on stdin. For example: ${retry}`],
    ["question-unanswered-flag-or-stdin", "Pass --name, or pipe it in on stdin."],
    [
      "question-unanswered-flag-or-stdin-example",
      `Pass --name, or pipe it in on stdin. For example: ${retry}`,
    ],
    ["secret-unanswered", secret],
    ["secret-unanswered-example", `${secret} For example: ${retry}`],
    ["secret-unanswered-stdin", `Pipe it in on stdin. ${secret}`],
    ["secret-unanswered-stdin-example", `Pipe it in on stdin. ${secret} For example: ${retry}`],
  ])("words %s", (reason, hint) => {
    const worded = wordedError(
      new QuestionError("No name supplied", { reason, advice: { flag: "--name", retry } }),
    );

    expect(worded).toBeInstanceOf(ZitadelError);
    expect((worded as ZitadelError).hint).toBe(hint);
    expect((worded as ZitadelError).nextCommands).toEqual([retry]);
  });

  it("tells a script to ask a person before passing --force", () => {
    const worded = wordedError(
      new QuestionError("Cannot reset without --force", {
        reason: "question-unconfirmed",
        details: { question: "Delete?" },
      }),
    );

    expect(worded).toMatchObject({
      code: "E_CONFIRMATION_REQUIRED",
      hint: "Ask a person first: Delete? Pass --force only once they agree.",
      details: { question: "Delete?" },
    });
    expect((worded as ZitadelError).nextCommands).toBeUndefined();
  });
});

describe("wordedError with what the run knows", () => {
  const retry = "zitadel upgrade" as SuggestedCommand;

  it("names the command that retries a release lookup", () => {
    expect(wordedError(new ReleaseLookupError().given({ retry }))).toMatchObject({
      code: "E_NETWORK",
      nextCommands: [retry],
    });
  });

  it("names what a failed install said and how to run it again", () => {
    const failure = new InstallError("npm install" as never, new Error("disk full")).given({
      problem: "disk full",
      install: "npm install",
      retry,
    });

    const worded = wordedError(failure) as ZitadelError;

    expect(worded.hint).toBe("disk full. Nothing else changed; fix that and rerun.");
    expect(worded.nextCommands).toEqual(["npm install", retry]);
    expect(worded.details).toBeUndefined();
  });

  it("leaves out a next command the run did not give", () => {
    expect((wordedError(new ReleaseLookupError()) as ZitadelError).nextCommands).toBeUndefined();
  });
});

describe("the layering of hints", () => {
  const source = join(import.meta.dirname, "../../../../src");
  const files = readdirSync(join(source, "lib"), { recursive: true, encoding: "utf8" }).filter(
    (file) => {
      return (
        file.endsWith(".ts") &&
        !["errors.ts", "suggestion/run.ts", "zitadel/resources/branding/types.ts"].includes(file)
      );
    },
  );

  it.each(files)("lib/%s writes no hint", (file) => {
    expect(readFileSync(join(source, "lib", file), "utf8")).not.toMatch(/^\s+hint[:,]/m);
  });

  it("words a failure only in the base command and doctor", () => {
    const callers = readdirSync(join(source, "cli"), { recursive: true, encoding: "utf8" })
      .filter((file) => {
        return file.endsWith(".ts") && file !== "core/advice.ts";
      })
      .filter((file) => {
        return readFileSync(join(source, "cli", file), "utf8").includes("wordedError(");
      })
      .sort();

    expect(callers).toEqual([
      "commands/doctor/checks/types.ts",
      "commands/doctor/index.ts",
      "core/base.ts",
    ]);
  });

  it("exports no hint text from the table's file but the table", () => {
    const exported = [
      ...readFileSync(join(source, "cli/core/advice.ts"), "utf8").matchAll(
        /^export (?:type|const|function) (\w+)/gm,
      ),
    ].map((match) => {
      return match[1];
    });

    expect(exported).toEqual(["Advice", "WORDINGS", "wordedError"]);
  });

  it.each(["cli/commands/server/start.ts", "cli/commands/upgrade.ts"])(
    "%s leaves the wording of lib failures to the table",
    (file) => {
      expect(readFileSync(join(source, file), "utf8")).not.toMatch(
        /new ZitadelError\(|START_HINTS/,
      );
    },
  );
});
