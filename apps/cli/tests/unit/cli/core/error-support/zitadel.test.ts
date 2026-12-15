import { describe, expect, it } from "vitest";

import { wordedError } from "@/cli/core/error-support";
import {
  BrokenFilesError,
  BrokenFlowsError,
  ConfigError,
  ConflictError,
  InvalidHandleError,
  NotFoundError,
  SchemaNotFoundError,
} from "@/lib/zitadel";

const rows = [
  {
    reason: "client-id-mismatch",
    error: new ConfigError("client id differs", { reason: "client-id-mismatch" }),
    hint: "Edit the connection file to change its client id, or run the command without one to reuse it.",
  },
  {
    reason: "connection-exists",
    error: new ConfigError("connection exists", { reason: "connection-exists" }),
    hint: "A connection file is yours to keep, so it is never replaced or removed. Remove it to scaffold a fresh one, or keep it and enable the provider to reuse it.",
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
    error: new ConfigError("two connections share a slug", { reason: "duplicate-connection-slug" }),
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
    reason: "method-in-use",
    error: new BrokenFlowsError({
      kind: "method-in-use",
      method: "password",
      file: ".zitadel/flows/login.json",
      heading: "Disabling password would break a login flow:",
      issues: [],
      uses: [],
    }),
    hint: "Edit those steps first; login flows are not edited for you. From each step, remove its x-auth-methods#password field. `zitadel deploy --dry-run` checks the edited flow; then run the command again.",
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
    hint: "user offers: github, apple. Connections under .zitadel/idps/: github.",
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
    error: new ConfigError("reference leaves the project", { reason: "reference-outside-project" }),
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
      ".zitadel/idps/github.json already exists and is not the github connection",
      {
        reason: "slug-taken-by-file",
        details: { file: ".zitadel/idps/github.json", slug: "github", catalog: false },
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
    hint: 'Rename the action "sso" on step "select" (and its transition), then run auth-method sso enable again.',
  },
  {
    reason: "sso-lossy-rename",
    error: new ConfigError("rename would lose purpose", {
      reason: "sso-lossy-rename",
      details: { step: "select", transition: "next" },
    }),
    hint: 'Remove purpose and action from the transition "next" on step "select", then run auth-method sso enable again.',
  },
  {
    reason: "sso-rename-to-action",
    error: new ConfigError("transition renamed to an action", {
      reason: "sso-rename-to-action",
      details: { step: "select", action: "sso" },
    }),
    hint: 'Rename the action "sso" on step "select" (and its transition), then run auth-method sso enable again.',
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
      { path: ".zitadel/idps/github.json", problem: "missing protocol" },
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

  it.each(["flows-unchecked", "method-in-use"])("suggests the dry-run deploy for %s", (reason) => {
    expect(wordedError(errorOf(reason), "/work")).toMatchObject({
      nextCommands: [{ id: "deploy", flags: { dryRun: true } }],
    });
  });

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
