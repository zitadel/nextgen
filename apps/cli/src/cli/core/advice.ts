import { resolve } from "node:path";

import { CUSTOM_PROVIDER } from "@zitadel/config/idp";

import { SERVER } from "@/constants";
import { interpolate, type Placeholders } from "@/cli/core/refusal";
import type { BackendError, BackendKind, BackendReason } from "@/lib/backend";
import { Cmd } from "@/lib/cmd";
import type { EnvironmentError, EnvironmentReason } from "@/lib/environment";
import { toZitadelError, ZitadelError, ZitadelLibError } from "@/lib/errors";
import type { GitReason } from "@/lib/git";
import type { IdpError, IdpReason } from "@/lib/idp/errors";
import { isObject } from "@/lib/json";
import { PM } from "@/lib/pm";
import type { ProjectReason } from "@/lib/project";
import type { PublishError, PublishReason } from "@/lib/publish/errors";
import { LocalServerError, type LocalServerErrorKind } from "@/lib/server";
import type { ServerUrlReason } from "@/lib/server/url-error";
import type { SignInReason } from "@/lib/sign-in/errors";
import { shellCommand, type Suggested, suggestedCommandOf } from "@/lib/suggestion";
import type { SyncStateReason } from "@/lib/sync/errors";
import type { TtlReason } from "@/lib/ttl";
import { CliPackage, type UpgradeReason } from "@/lib/upgrade";
import type { VariableViewReason } from "@/lib/variable/errors";
import {
  BrokenFlowsError,
  CONFIG_DIRECTORIES,
  type ConfigError,
  type ConfigReason,
  PASSWORD_FIELD,
  UserSchema,
} from "@/lib/zitadel";

/**
 * What the CLI says of one reason an error states beyond what the error says of
 * itself: the hint that goes with it and the commands to run next. The message
 * and the facts are the error's own; a library never says what to do.
 */
export type Advice = Readonly<{
  /** The hint, `{name}` filled from the error's fields, its details, its message and `values`. */
  hint?: string;
  /** What to run next. */
  next?: readonly Suggested[];
  /** Values the hint is filled from. */
  values?: Placeholders;
  /** The hint when the failing record or file sits in another folder than the run's. */
  elsewhere?: string;
  /** The hint when a server another folder started is running. */
  running?: string;
  /** The details the report shows, when they are not the error's own. */
  details?: Readonly<Record<string, unknown>>;
}>;

/**
 * What works out a reason's advice from the error and the folder the run acts on.
 * It is written as a method type so the table can hold rows for every error class
 * under one type; each row is checked against its own class by {@link Wordings}.
 */
type Derive<E extends Error> = {
  derive(error: E, cwd: string): Advice;
}["derive"];

/**
 * The advice of every reason one package states: the advice itself, or a
 * function of the error class that package raises. The parameter is checked
 * strictly, so a row cannot read a field its class does not have.
 */
type Wordings<Reason extends string, Raised extends ZitadelLibError = ZitadelLibError> = {
  readonly [R in Reason]: Advice | ((error: Raised, cwd: string) => Advice);
};

/** The check a developer runs to see every error a flow has. */
const DRY_RUN = [{ id: "deploy", flags: { dryRun: true } }] as const;

/**
 * The names a platform error envelope lists under `key`, if any: the dotted
 * field paths it blames (`fields`), or what it reports missing (`missing`).
 *
 * The envelope nests them under `details`, and the server wraps its own
 * `details` map in the response's `details` field, so the names arrive at
 * `body.details.details.<key>`. Both depths are read: the extra wrapper is
 * the serialiser's doing rather than part of the contract, and a reader that
 * insisted on it would go silent the day it goes away.
 */
function listedInDetails(
  body: unknown,
  key: "fields" | "missing",
  seen = new Set<string>(),
  depth = 0,
): string[] {
  if (depth >= 4 || !isObject(body)) {
    return [...seen];
  }
  const listed = (body as Record<string, unknown>)[key];
  if (Array.isArray(listed)) {
    for (const name of listed) {
      if (typeof name === "string" && name !== "") {
        seen.add(name);
      }
    }
  }

  return listedInDetails((body as { details?: unknown }).details, key, seen, depth + 1);
}

/**
 * The resources a refusal names, one line each: `<kind> <handle>: <message>`.
 * A rejected release carries the reason per schema or flow under
 * `details.resources`, and the top-level message only says the release was
 * invalid, so without these lines the reason shows only in `--json`. A flow
 * keeps its reason in the resource's own `details.details`, behind a generic
 * message, so that text is appended when the message does not already hold it.
 * A connection names what it refused there too, as a list: the fields an
 * `idp.field_immutable` blames, or the endpoints an `idp.endpoints_partial`
 * reports missing. Those are appended the same way.
 */
function rejectedResources(body: unknown, depth = 0): readonly string[] {
  if (depth >= 4 || !isObject(body)) {
    return [];
  }
  const listed = (body as Record<string, unknown>).resources;
  if (Array.isArray(listed)) {
    return listed.flatMap((item) => {
      return resourceLine(item) ?? [];
    });
  }
  return rejectedResources((body as { details?: unknown }).details, depth + 1);
}

/**
 * One resource a refusal names, as a line.
 *
 * @param item - The resource as the body lists it.
 * @returns `<kind> <handle>: <message>`, or nothing when it says none.
 */
function resourceLine(item: unknown): string | undefined {
  if (!isObject(item)) {
    return undefined;
  }
  const { kind, handle, message, details } = item as Record<string, unknown>;
  const reason = typeof message === "string" ? message : "";
  const nested = isObject(details) ? (details as Record<string, unknown>).details : undefined;
  const detail =
    typeof nested === "string"
      ? nested
      : [...listedInDetails(details, "fields"), ...listedInDetails(details, "missing")].join(", ");
  const text =
    detail === "" || reason.includes(detail) ? reason : [reason, detail].filter(Boolean).join(": ");
  if (text === "") {
    return undefined;
  }
  const subject = [kind, handle]
    .filter((part) => {
      return typeof part === "string" && part !== "";
    })
    .join(" ");

  return subject === "" ? text : `${subject}: ${text}`;
}

/**
 * What the CLI says of every reason a lib error states, one row each. A reason
 * with no row fails typecheck, and a reason with two rows fails typecheck too.
 */
export const WORDINGS: Readonly<Record<string, Advice | Derive<ZitadelLibError>>> = {
  "admin-malformed": adminMalformed,
  "admin-not-found": {
    hint: "Check `zitadel logs` first: a server that failed the lookup reports it the same way. If the logs show no error, the local data directory predates the local admin — `zitadel reset --force` deletes the local data so `zitadel start` can import it again.",
    next: [{ id: "logs" }],
  },
  "admin-unreadable": {
    hint: "Check that {path} is readable by you; `zitadel start` writes it owner-only.",
  },
  "backend-endpoint-missing": {
    hint: "The server and this CLI are different versions; a server from before the API moved under /api/v1 answers every call so. Run the CLI release that matches the server, or upgrade the server.",
  },
  "backend-failed": {},
  "backend-flow-unnamed": {
    hint: "Run `flow-definition list` to see the flows this project has.",
  },
  "backend-method-not-offered": {
    hint: "Pass -X with one of {offered}.",
  },
  "backend-operation-method": {
    hint: "Leave out -X, or pass -X {method}.",
  },
  "backend-operation-unknown": backendOperationUnknown,
  "backend-path-unknown": {
    hint: "List the paths with `zitadel api ls`.",
  },
  "backend-rejected": backendRejected,
  "backend-release-revoked": {
    hint: "A revoked release can never be served again. Change the configuration so it builds a new release.",
  },
  "backend-schema-unnamed": {
    hint: "Run `schema list` to see the object types this project has.",
  },
  "backend-team-unnamed": {
    hint: "Run `team list` to see the teams this project has.",
  },
  "backend-timeout": {
    hint: "The server accepted the connection but did not answer in time. Check that it is healthy, then retry.",
  },
  "backend-unreachable": {
    hint: "Check your connection and the server URL (ZITADEL_URL or --server).",
  },
  "backend-unreadable": {
    hint: "The server answered, but its response could not be read. Check any proxy between you and the server, then retry.",
  },
  "backend-user-ambiguous": {
    hint: "Name the user by their id instead. Run `user list` to find it.",
  },
  "backend-user-too-long": {
    hint: "Name the user by their id instead. Run `user list` to find it.",
  },
  "backend-user-unnamed": {
    hint: "Run `user list` to see the users this project has.",
  },
  "backend-variable-unset": backendVariableUnset,
  "broken-files": {
    hint: "Fix the files named above, then run the command again; nothing was changed.",
  },
  "bundle-too-large": {},
  "cannot-launch": {
    hint: "Check that the server binary exists and can be run, or reinstall @zitadel/cli.",
    next: [suggestedCommandOf(PM.named("npm").add([`${CliPackage.NAME}@latest`]))],
  },
  "client-id-mismatch": {
    hint: "Edit the connection file to change its client id, or run the command without one to reuse it.",
  },
  "connection-exists": {
    hint:
      "A connection file is yours to keep, so it is never replaced or removed. " +
      "Remove it to scaffold a fresh one, or keep it and enable the provider to reuse it.",
  },
  "directory-in-the-way": {
    hint: "Remove {file}, which is a directory where a file is expected, then run the command again.",
  },
  "docker-failed": {
    hint: "Check that Docker is installed, running, and reachable from this shell.",
    next: [{ id: "doctor" }],
  },
  "docker-unavailable": {
    hint: "Docker is required only for the managed local runtime (`zitadel start` and `--server local`). Start Docker, then retry; or target a remote server with `--server <url>`.",
    next: [{ id: "doctor" }],
  },
  "duplicate-connection-file": {
    hint: "Keep the one this project should use and remove the others, then run the command again.",
  },
  "duplicate-connection-slug": {
    hint: "A slug names one connection. Remove or rename all but one, then run the command again.",
  },
  "duplicate-handle": {
    hint: "Remove or fix all but one of them, then run the command again.",
  },
  "env-unreadable": {
    hint: "The file {path} exists but could not be read; fix its permissions or remove it.",
  },
  "environment-file-missing": {},
  "environment-flags-conflict": {
    hint: "--env picks the .env.<name>.local files; --env-file names one file outright.",
  },
  "environment-name-invalid": {
    hint:
      "The {source} environment name may use only letters, digits, dot, dash and underscore, " +
      'may not contain "..", and may not be `local` or end in `.local`. ' +
      "Pass a safe --env or set ZITADEL_ENV.",
  },
  "environment-server-invalid": {
    hint: `Fix or remove ZITADEL_URL in {source}; it must be a URL such as ${SERVER}.`,
  },
  "environment-variable-missing": environmentVariableMissing,
  "external-schema": {
    hint:
      "Its sign-in methods live in the schema at its url, which the server fetches. " +
      "Edit x-auth-methods there instead.",
  },
  "file-blocked": {
    hint: "Remove {blocker}, which is a file where a directory is needed, then run the command again.",
  },
  "file-exists": {
    hint: "Move or rename the file that is already there, then run the command again.",
  },
  "file-unreadable": {
    hint: "Check that the file is readable, then run the command again.",
  },
  "flows-broken": {
    hint: "Fix the steps named above, then run the command again.",
  },
  "flows-unchecked": {
    hint: "Fix those errors first (`zitadel deploy --dry-run` reports them too), then run the command again.",
    next: DRY_RUN,
  },
  "git-failed": {},
  "idp-custom-incomplete": {
    hint: "Describe the connection, e.g. {example}",
  },
  "idp-provider-unknown": idpProviderUnknown,
  "idp-setting-invalid": {
    hint: "Fix {flag} and run the command again.",
  },
  "idp-setting-needs-custom": idpSettingNeedsCustom,
  "invalid-handle": {
    hint: "A handle must be a single name, without slashes or dots that climb out of its directory.",
  },
  "json-not-object": {},
  "method-in-use": methodInUse,
  "no-flow-for-schema": {
    hint:
      "The provider is offered by a flow, and none of the files under .zitadel/flows/ " +
      "names this schema. Check that the flow's user_schema names the schema's objectType.",
  },
  "no-free-port": {
    hint: "Free a port, or pick one with `zitadel start --port <port>`.",
  },
  "no-provider": noProvider,
  "no-sign-in-left": {},
  "not-oidc-connection": {
    hint: "Fix the file, or choose another slug, then run the command again.",
  },
  "not-responding": {
    hint: "No healthy local server responded at {server_url}. Run `zitadel start` to bring it back.",
    elsewhere:
      "No healthy local server responded at {server_url}. It was started in {directory}, so run `zitadel start --cwd {directory}` to bring it back.",
    next: [{ id: "start" }],
  },
  "not-running": {
    hint: "No local server has been started in this directory or a parent. Run `zitadel start`, or name a server another directory started with --server <url>.",
    running:
      "No local server has been started in this directory or a parent. The one started in {running_directory} answers at {running_url}: pass --server {running_url} to use it, or run `zitadel start` to give this directory its own.",
    next: [{ id: "start" }],
  },
  "not-started": {
    hint: "Run `zitadel start` first.",
    next: [{ id: "start" }],
  },
  "nothing-to-deploy": {
    hint: "Add a schema, flow, policy, branding, application or OAuth settings under .zitadel/, or run `zitadel project create` to start from a default configuration.",
  },
  "outside-config": {
    hint: "Files are only written and removed inside .zitadel/.",
  },
  "package-missing": {
    hint: "Reinstall @zitadel/cli so npm can install @zitadel/server and its platform package.",
    next: [suggestedCommandOf(PM.named("npm").add([`${CliPackage.NAME}@latest`]))],
  },
  "password-needs-identifier": {
    hint:
      "A password is checked against the user found by the schema's identifier. " +
      'Set "x-identifier" to the property users sign in with, e.g. "email", then run the command again.',
  },
  "password-policy-invalid": {
    hint: "Setup keeps an existing policy file and deploys it, so fix it against .zitadel/meta/policy.json or move it aside to start from an empty one.",
  },
  "permit-mismatch": {
    hint: "A reset acts on one folder only. Run it from the folder whose server you mean to reset.",
  },
  "platform-missing": {
    hint: "Stop it, then start it again so it boots with the platform project and the local admin.",
    next: [{ id: "stop" }, { id: "start" }],
  },
  "port-in-use": {
    hint: "Stop whatever holds the port, or pick another with `zitadel start --port <port>`.",
  },
  "processes-did-not-stop": {
    hint: "Inspect the failed process IDs and stop them manually, then rerun `zitadel stop --all`.",
  },
  "processes-unlistable": {
    hint: "This machine cannot list its processes (no usable `ps`), so the CLI cannot tell whether a local server still runs on the data. Stop the local Zitadel server yourself, then run the command again.",
  },
  "project-config-missing": {
    hint: "Create the project first.",
    next: [{ id: "project:create", flags: { origin: "<url>" } }],
  },
  "project-env-line-break": {
    hint: "A .env value is a single line; remove the newline or store the value another way.",
  },
  "project-env-unquotable": {
    hint: "Set it in the process environment instead of a .env file.",
  },
  "project-secret-missing": {
    hint: "Run `zitadel doctor --fix` to restore the project secret from .env.development.local.",
    next: [{ id: "doctor", flags: { fix: true } }],
  },
  "project-server-mismatch": {
    hint: "Put back the server zitadel.json named, or set ZITADEL_URL in {file} to the server the project is on.",
  },
  "publish-client-secret-missing": publishClientSecretMissing,
  "publish-client-secret-not-secret": publishClientSecretNotSecret,
  "publish-connection-variable-missing": publishConnectionVariableMissing,
  "publish-connection-variable-wrong-kind": publishConnectionVariableWrongKind,
  "publish-credentials-share-variable": {
    hint: "Give each its own variable: a plain one for the client id, a secret one for the client secret.",
  },
  "publish-release-body-invalid": {},
  "publish-validation-failed": publishValidationFailed,
  "record-malformed": {
    hint: "Run `zitadel reset --force`, then `zitadel start`.",
    elsewhere:
      "Reset the local runtime, then start it again, each with the --cwd of the directory that holds it.",
    next: [{ id: "reset", flags: { force: true } }, { id: "start" }],
  },
  "record-unreadable": {
    hint: "Check that {path} and its directory are readable by you.",
  },
  "reference-alias": {
    hint: "Use the file's full name, with no trailing dot or space and no `:`.",
  },
  "reference-outside-project": {
    hint:
      "Keep referenced files inside the project, next to the file that references them; " +
      "a symlink on the way must resolve inside the project too.",
  },
  "reference-secret": {
    hint: "Reference a file that holds no secret, because a deploy uploads what it names.",
  },
  "reference-unreadable": {
    hint: "Create the referenced file or fix the path.",
  },
  "schema-ambiguous": {},
  "schema-not-found": {},
  "second-descriptor": {
    hint: "A project has a single {what}; keep one descriptor under {directory}/.",
  },
  "server-did-not-start": {
    hint: "Read `zitadel logs` for why the server did not become healthy, then run `zitadel start` again.",
    next: [{ id: "logs" }, { id: "start" }],
  },
  "server-did-not-stop": {
    hint: "Inspect the local runtime process and stop it manually, then rerun the command.",
  },
  "server-url-invalid": {
    hint: "Use a URL like {example}.",
  },
  "server-url-not-http": {
    hint: "Use a URL like {example}.",
  },
  "session-exchange-failed": {
    hint: "Check `zitadel logs` for why the local server refused the admin's session.",
  },
  "shared-credentials": {
    hint: "Give client_id and client_secret separate ${{ NAME }} references, then run the command again.",
  },
  "shared-variable": {
    hint: "Point one of them at a variable of its own, then run the command again.",
  },
  "sign-in-authorization-failed": {
    next: [{ id: "login" }],
  },
  "sign-in-discovery-failed": {},
  "sign-in-ended": {
    hint: "Sign in again.",
    next: [{ id: "login" }],
  },
  "sign-in-issuer-mismatch": {},
  "sign-in-metadata-unusable": {},
  "sign-in-no-access-token": {},
  "sign-in-no-config-dir": {
    hint: "Set XDG_CONFIG_HOME to a directory you own, then sign in again.",
  },
  "sign-in-no-pkce": {},
  "sign-in-oauth-unsupported": {
    hint: "The server needs oauth.enabled and its platform project. Use a project secret or a personal access token there instead.",
  },
  "sign-in-refresh-failed": {},
  "sign-in-timed-out": {
    hint: "Run `zitadel login` again, and open the link before --timeout passes.",
    next: [{ id: "login" }],
  },
  "sign-in-token-exchange-failed": {
    next: [{ id: "login" }],
  },
  "sign-in-unreachable": {},
  "signup-policy-invalid": {
    hint: "Setup keeps an existing policy file and deploys it, so fix it against .zitadel/meta/policy.json or move it aside to start from the default.",
  },
  "slug-taken": {
    hint:
      "An applied connection keeps its issuer, and the server compares it exactly, so even a trailing slash names another provider. " +
      "Choose another slug for this connection, then move the schemas and flows that name the old one to it.",
  },
  "slug-taken-by-file": slugTakenByFile,
  "slug-taken-elsewhere": {
    hint: "Point it at the provider if it is that connection. Otherwise change its slug, in the file and in the schemas and flows that name it, then run the command again.",
  },
  "sso-action-collision": {
    hint: 'Rename the action "{action}" on step "{step}" (and its transition), then run auth-method sso enable again.',
  },
  "sso-lossy-rename": {
    hint: 'Remove purpose and action from the transition "{transition}" on step "{step}", then run auth-method sso enable again.',
  },
  "sso-rename-to-action": {
    hint: 'Rename the action "{action}" on step "{step}" (and its transition), then run auth-method sso enable again.',
  },
  "start-in-progress": {
    hint: "Wait for it to finish, or delete {lock_file} if no start is running.",
  },
  "sync-state-unreadable": {
    hint: "The file records which platform resource each local file was synced as. Fix or remove it, then run this command again.",
  },
  "ttl-invalid": {
    hint: "Use a whole number followed by s, m, h or d, e.g. 7d, 12h or 90m.",
  },
  "uneditable-region": {
    hint:
      "This command edits that region, and it is not the shape it edits. " +
      "Fix it against the dialect in .zitadel/meta/, then run the command again.",
  },
  "unusable-setting": {
    hint: "Fix it in that file, or choose another slug.",
  },
  "upgrade-install-failed": {},
  "upgrade-release-lookup-failed": {},
  "variable-not-boolean": {
    hint: "A boolean variable is exactly true or false.",
  },
  "variable-not-number": {
    hint: "Write it as a JSON number, such as 5, -1.5 or 1e3.",
  },
  "variable-number-too-large": {
    hint: "Store it as a string, which keeps every digit.",
  },
  "wizard-definition-invalid": {},
} satisfies Wordings<BackendKind | BackendReason, BackendError> &
  Wordings<ConfigReason, ConfigError> &
  Wordings<EnvironmentReason, EnvironmentError> &
  Wordings<IdpReason, IdpError> &
  Wordings<LocalServerErrorKind, LocalServerError> &
  Wordings<PublishReason, PublishError> &
  Wordings<
    | GitReason
    | ProjectReason
    | ServerUrlReason
    | SignInReason
    | SyncStateReason
    | TtlReason
    | UpgradeReason
    | VariableViewReason
    | "wizard-definition-invalid"
  >;

/**
 * The advice for a `backend-operation-unknown` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function backendOperationUnknown(error: BackendError): Advice {
  const near = isObject(error.details) ? error.details.near : undefined;
  if (Array.isArray(near) && near.length > 0) {
    return {
      hint: "Did you mean {near}? List them all with `zitadel api ls`.",
      values: { near: near.join(", ") },
    };
  }

  return { hint: "List them with `zitadel api ls`, or give a path such as /users/query." };
}

/**
 * The advice for a `backend-rejected` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function backendRejected(error: BackendError): Advice {
  const fields = listedInDetails(error.body, "fields");
  const missing = listedInDetails(error.body, "missing");
  const resources = rejectedResources(error.body);
  const hint = [
    ...(resources.length > 0 ? [`${resources.join("; ")}.`] : []),
    ...(fields.length > 0
      ? [
          `The server rejected ${new Intl.PluralRules("en").select(fields.length) === "one" ? "this field" : "these fields"}: ${fields.join(", ")}.`,
        ]
      : []),
    ...(missing.length > 0
      ? [
          `The server reports ${new Intl.PluralRules("en").select(missing.length) === "one" ? "this endpoint" : "these endpoints"} missing: ${missing.join(", ")}.`,
        ]
      : []),
  ].join(" ");

  return hint === "" ? {} : { hint };
}

/**
 * The advice for a `backend-variable-unset` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function backendVariableUnset(error: BackendError): Advice {
  if (isObject(error.details) && error.details.kind === "preview") {
    return { hint: "A name has a preview value only once one is set with `--preview`." };
  }

  return { hint: "Set one with `variable set`." };
}

/**
 * The advice for a `environment-variable-missing` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function environmentVariableMissing(error: EnvironmentError): Advice {
  const facts = { ...error.details, ...error.adviceFacts };
  const environment = String(facts.environment ?? "");
  const variable = String(facts.variable ?? "");
  const boundFile = String(facts.bound_file ?? "");
  const file =
    typeof facts.env_file === "string"
      ? facts.env_file
      : facts.bound === true
        ? boundFile
        : undefined;
  const sources = Array.isArray(facts.consulted) ? facts.consulted.join(", ") : "";
  const consulted = `Consulted, in order: ${sources}.`;
  if (file === undefined && facts.has_project_id !== true) {
    const cwd = typeof facts.cwd === "string" ? facts.cwd : undefined;
    const creating = environment === "development";

    return {
      hint: `${consulted} Set ${variable} in ${boundFile} or the process environment${creating ? ", or create the project" : ""}.`,
      next: creating
        ? [
            {
              id: "project:create",
              flags: {
                origin: "<url>",
                ...(cwd === undefined || cwd === process.cwd() ? {} : { cwd }),
              },
            },
          ]
        : [],
    };
  }

  return {
    hint: `${consulted} Set ${variable} in ${file ?? boundFile} or the process environment.`,
  };
}

/**
 * The advice for a `idp-provider-unknown` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function idpProviderUnknown(error: IdpError): Advice {
  const known = Array.isArray(error.details.known) ? error.details.known : [];

  return {
    hint: "Use one of {known}.",
    values: { known: known.join(", ") },
  };
}

/**
 * The advice for a `idp-setting-needs-custom` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function idpSettingNeedsCustom(error: IdpError): Advice {
  const flags = Array.isArray(error.details.flags) ? error.details.flags : [];

  return {
    hint: `Add {provider} ${CUSTOM_PROVIDER}, or remove {remainder}.`,
    values: {
      provider: String(error.details.provider),
      remainder: new Intl.PluralRules("en").select(flags.length) === "one" ? "it" : "them",
    },
  };
}

/**
 * The advice for a `method-in-use` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function methodInUse(error: ConfigError): Advice {
  if (!(error instanceof BrokenFlowsError) || error.method === undefined) {
    return {};
  }
  const emptied = error.uses.filter((use) => {
    return use.keeps.length === 0;
  });
  const incoming = emptied.flatMap((use) => {
    return use.staying;
  });
  const viaPurpose = incoming.some((item) => {
    return item.purpose !== undefined;
  });
  const retargets =
    incoming.length > 0
      ? [
          viaPurpose
            ? "retarget the transitions listed for it (one marked via purposes.<key> follows that key instead)"
            : "retarget the transitions listed for it",
        ]
      : [];
  const repoints = emptied.some((use) => {
    return use.entryFor.length > 0;
  })
    ? ["point the purposes key it is the entry step of at another step"]
    : [];
  const fixes = [...retargets, ...repoints];
  const deletion =
    fixes.length > 0
      ? `Delete a step left with no field or sign-in method: ${fixes.join(", and ")}.`
      : "Delete a step left with no field or sign-in method.";
  const removed =
    error.method === "password"
      ? `${PASSWORD_FIELD} field`
      : "passkey actions and their transitions";

  return {
    hint: [
      `Edit those steps first; login flows are not edited for you. From each step, remove its ${removed}.`,
      ...(emptied.length > 0 ? [deletion] : []),
      "`zitadel deploy --dry-run` checks the edited flow; then run the command again.",
    ].join(" "),
    next: DRY_RUN,
  };
}

/**
 * The advice for a `no-provider` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function noProvider(error: ConfigError): Advice {
  const { offered, connections } = error.details;

  return {
    hint: `{schema} offers: {offered}. Connections under ${CONFIG_DIRECTORIES.connections}/: {connections}.`,
    values: {
      offered: Array.isArray(offered) && offered.length > 0 ? offered.join(", ") : "none",
      connections:
        Array.isArray(connections) && connections.length > 0 ? connections.join(", ") : "none",
    },
  };
}

/**
 * The advice for a `publish-client-secret-missing` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function publishClientSecretMissing(error: PublishError): Advice {
  return {
    hint: "Publish it as a secret with the command below, then deploy again.",
    next: [
      {
        id: "variable:set",
        args: { name: String(error.details.variable) },
        flags: { secret: true, preview: error.adviceFacts.preview === true },
      },
    ],
  };
}

/**
 * The advice for a `publish-client-secret-not-secret` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function publishClientSecretNotSecret(error: PublishError): Advice {
  return {
    hint: "A client secret must be a secret variable: publish it with the command below.",
    next: [
      {
        id: "variable:set",
        args: { name: String(error.details.variable) },
        flags: { secret: true, preview: error.adviceFacts.preview === true },
      },
    ],
  };
}

/**
 * The advice for a `publish-connection-variable-missing` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function publishConnectionVariableMissing(error: PublishError): Advice {
  return {
    hint: "Publish it with the command below, then deploy again.",
    next: [
      {
        id: "variable:set",
        args: { name: String(error.details.variable) },
        flags: {
          secret: error.details.field === "client_secret",
          preview: error.adviceFacts.preview === true,
        },
      },
    ],
  };
}

/**
 * The advice for a `publish-connection-variable-wrong-kind` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function publishConnectionVariableWrongKind(error: PublishError): Advice {
  const wantsSecret = error.details.field === "client_secret";

  return {
    hint: wantsSecret
      ? "The client secret must be a secret variable: publish it with the command below."
      : "The client id must be a plain variable the engine can read back: publish it with the command below, without --secret.",
    next: [
      {
        id: "variable:set",
        args: { name: String(error.details.variable) },
        flags: { secret: wantsSecret, preview: error.adviceFacts.preview === true },
      },
    ],
  };
}

/**
 * The advice for a `publish-validation-failed` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function publishValidationFailed(error: PublishError): Advice {
  const issues: unknown = error.details.issues;
  const findings = (Array.isArray(issues) ? issues : []).flatMap((issue: unknown) => {
    return isObject(issue) && typeof issue.rule === "string" && typeof issue.message === "string"
      ? [{ rule: issue.rule, message: issue.message }]
      : [];
  });
  const literalSecret = findings.some((finding) => {
    return finding.rule === "connection/literal-secret";
  });
  const refusedKey = findings.some((finding) => {
    return UserSchema.refusesKey(finding);
  });
  const fix = literalSecret
    ? 'Publish a secret with the command below and reference it as "${{ NAME }}".'
    : "Fix the files named above and rerun; no changes were made.";
  const hint = refusedKey
    ? `${fix} A key a newer Zitadel server added needs a CLI as new as the server.`
    : fix;

  return literalSecret
    ? {
        hint,
        next: [{ id: "variable:set", args: { name: "NAME" }, flags: { secret: true } }],
      }
    : { hint };
}

/**
 * The advice for a `slug-taken-by-file` failure, from the facts the error carries.
 *
 * @param error - The error.
 * @returns The advice.
 */
function slugTakenByFile(error: ConfigError): Advice {
  return {
    hint:
      error.details.catalog === true
        ? "Rename or remove that file, then run the command again."
        : "Rename or remove that file, or choose another slug, then run the command again.",
  };
}

/**
 * The advice for an `admin-malformed` failure: the file is removed before the
 * reset, because a reset keeps it and the server would hold the old password.
 *
 * @param error - The error.
 * @returns The advice.
 */
function adminMalformed(error: LocalServerError): Advice {
  const path = error.details.path;

  return {
    hint: "Delete {path} and run `zitadel reset --force`, then `zitadel start`. Both are needed: reset keeps the file, and deleting it alone leaves the server holding the old password.",
    next: [
      ...(typeof path === "string" ? [shellCommand("rm", Cmd.quote(path))] : []),
      { id: "reset", flags: { force: true } },
      { id: "start" },
    ],
  };
}

/**
 * What the CLI says of a failed file operation, by the errno the system, or
 * the folder the CLI reads and writes through, gave it. A code with no entry
 * is reported as it states itself.
 */
const ERRNO_WORDINGS: Readonly<Record<string, Advice>> = {
  EACCES: { hint: "Check file permissions or run with the right user." },
  EPERM: { hint: "Check file permissions or run with the right user." },
  EEXIST: { hint: "A file already exists. Use --force to overwrite or remove it first." },
  ENOENT: { hint: "A required file or directory is missing." },
  ELINK: {
    hint: "Replace the link the message names with a real file or folder inside the project, then run the command again.",
  },
  ELOOP: {
    hint: "Replace one of the links the message names with a real file or folder, then run the command again.",
  },
  EALIAS: {
    hint: "Use the file's full name, with no trailing dot or space, no `:` and no short form such as `ZITADE~1`.",
  },
  EOUTSIDE: {
    hint: "Name a path inside the project; the CLI does not read or write outside it.",
  },
};

/**
 * What to say of a failure of the local server: the server package names what
 * failed, and this says what to do about it. Where the failing record or file
 * sits in another folder than this run's, the commands it suggests carry that
 * folder's `--cwd`, so they fix the right one.
 *
 * @param error - What the command threw.
 * @param advice - The advice for its kind.
 * @param cwd - The folder this run acts on, from the settled meta.
 * @returns The advice for it.
 */
function inFolder(error: LocalServerError, advice: Advice, cwd: string): Advice {
  const details: Record<string, unknown> = isObject(error.details) ? { ...error.details } : {};
  const { directory } = details;
  const elsewhere = typeof directory === "string" && resolve(directory) !== resolve(cwd);
  const steps = (advice.next ?? []).map((step) => {
    if (elsewhere && typeof step === "object" && (step.id === "reset" || step.id === "start")) {
      const flags = { ...("flags" in step ? step.flags : undefined), cwd: directory };

      return {
        next: { ...step, flags } as Suggested,
        args: [
          step.id,
          ...Object.entries(flags).flatMap(([name, value]) => {
            if (value === true) {
              return [`--${name}`];
            } else {
              return [`--${name}`, String(value)];
            }
          }),
        ],
      };
    } else {
      return { next: step, args: undefined };
    }
  });
  const next = steps.map((step) => {
    return step.next;
  });
  const retargeted = steps.flatMap((step) => {
    return step.args === undefined ? [] : [step.args];
  });
  const quoted = {
    ...details,
    ...Object.fromEntries(
      ["directory", "path", "running_directory"].flatMap((key) => {
        const value = details[key];

        return typeof value === "string" ? [[key, Cmd.quote(value)]] : [];
      }),
    ),
  };
  const running = typeof details.running_url === "string";
  const hint = [elsewhere && advice.elsewhere, running && advice.running, advice.hint].find(
    (text) => {
      return typeof text === "string";
    },
  );
  const visible = {
    ...Object.fromEntries(
      Object.entries(details).filter(([key]) => {
        return key !== "directory";
      }),
    ),
    ...(retargeted.length > 0 ? { suggested_args: retargeted } : {}),
  };
  return {
    hint: typeof hint === "string" ? hint : advice.hint,
    next,
    values: quoted,
    ...(Object.keys(visible).length === 0 ? {} : { details: visible }),
  };
}

/**
 * A failure with the advice for it.
 *
 * @param failure - The failure as the CLI reports it, without advice.
 * @param advice - What the CLI says of it.
 * @param values - What the hint's `{name}` placeholders are filled from.
 * @returns The failure with its hint and next commands.
 */
function advised(
  failure: ZitadelError,
  advice: Advice,
  values: Readonly<Record<string, unknown>>,
): ZitadelError {
  const filled = { ...values, ...advice.values };

  return new ZitadelError(failure.code, failure.message, {
    ...(advice.hint === undefined ? {} : { hint: interpolate(advice.hint, filled) }),
    ...(advice.next === undefined ? {} : { nextCommands: advice.next }),
    ...((advice.details ?? failure.details) === undefined
      ? {}
      : { details: advice.details ?? failure.details }),
  });
}

/**
 * A failure with the CLI's advice, or what was thrown as it was.
 *
 * Two things carry advice: a lib error, by its reason, and a file-system
 * error, by its errno. Everything else is reported as it states itself.
 *
 * @param error - What was thrown.
 * @param cwd - The folder the run acts on.
 * @returns The error with its hint and next commands, or `error` itself.
 */
export function wordedError(error: unknown, cwd: string): unknown {
  if (error instanceof ZitadelLibError) {
    const wording = WORDINGS[error.reason];
    if (wording === undefined) {
      return error;
    }
    const worded: Advice = typeof wording === "function" ? wording(error, cwd) : wording;
    const advice = error instanceof LocalServerError ? inFolder(error, worded, cwd) : worded;

    return advised(toZitadelError(error), advice, {
      ...Object.fromEntries(Object.entries(error)),
      ...error.details,
      ...error.adviceFacts,
      message: error.message,
    });
  }
  if (error instanceof Error && "code" in error && typeof error.code === "string") {
    const advice = ERRNO_WORDINGS[error.code];

    return advice === undefined ? error : advised(toZitadelError(error), advice, {});
  }

  return error;
}
