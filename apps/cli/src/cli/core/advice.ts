import type { LibReason } from "@/lib/lib-error";
import { resolve } from "node:path";

import { CUSTOM_PROVIDER } from "@zitadel/config/idp";

import { SERVER } from "@/constants";
import { interpolate, type Placeholders, WHOLE_PLACEHOLDER } from "@/cli/core/refusal";
import { Cmd } from "@/lib/cmd";
import { toZitadelError, ZitadelError, ZitadelLibError } from "@/lib/errors";
import { isObject } from "@/lib/json";
import { PM } from "@/lib/pm";
import { LocalServerError } from "@/lib/server";
import { shellCommand, type Suggested, suggestedCommandOf } from "@/lib/suggestion";
import { CliPackage } from "@/lib/upgrade";
import { CONFIG_DIRECTORIES, PASSWORD_FIELD } from "@/lib/zitadel";

/**
 * A suggestion as a row writes it: a flag that takes a boolean may be a
 * `{name}` placeholder, filled from the error's facts.
 */
type Templated<T> = T extends string
  ? T
  : T extends boolean
    ? T | `{${string}}`
    : T extends object
      ? { [K in keyof T]: Templated<T[K]> }
      : T;

/**
 * What the CLI says of one reason: the hint that goes with it and the commands
 * to run next. It is data only, with `{name}` filled from the error's facts. A
 * message that would need a condition is two reasons.
 */
export type Advice = Readonly<{
  /** The hint. One that fills to nothing is left out. */
  hint?: string;
  /** What to run next. */
  next?: readonly (Templated<Suggested> | `{${string}}`)[];
  /** Facts added to the report's details. */
  details?: Readonly<Record<string, unknown>>;
  /** What replaces the above when the failing record sits in another folder than the run's. */
  elsewhere?: Advice;
  /** What replaces the above when a server another folder started is running. */
  running?: Advice;
}>;

/** One row of advice for each of these reasons. */
type Wordings<Reason extends string> = Readonly<Record<Reason, Advice>>;

/** The check a developer runs to see every error a flow has. */
const DRY_RUN = [{ id: "deploy", flags: { dryRun: true } }] as const;

/**
 * What the CLI says of every reason a lib error states, one row each. A reason
 * with no row fails typecheck, and a reason with two rows fails typecheck too.
 */
export const WORDINGS: Readonly<Record<string, Advice>> = {
  "admin-malformed": {
    hint: "Delete {path} and run `zitadel reset --force`, then `zitadel start`. Both are needed: reset keeps the file, and deleting it alone leaves the server holding the old password.",
    next: [shellCommand("rm", "{path}"), { id: "reset", flags: { force: true } }, { id: "start" }],
    elsewhere: {
      next: [
        shellCommand("rm", "{path}"),
        { id: "reset", flags: { force: true, cwd: "{directory}" } },
        { id: "start", flags: { cwd: "{directory}" } },
      ],
      details: {
        suggested_args: [
          ["reset", "--force", "--cwd", "{directory}"],
          ["start", "--cwd", "{directory}"],
        ],
      },
    },
  },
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
    next: [{ id: "api:ls", flags: { json: true } }],
  },
  "backend-operation-method": {
    hint: "Leave out -X, or pass -X {method}.",
    next: [{ id: "api:ls", flags: { json: true } }],
  },
  "backend-operation-similar": {
    hint: "Did you mean {near}? List them all with `zitadel api ls`.",
    next: [{ id: "api:ls", flags: { json: true } }],
  },
  "backend-operation-unknown": {
    hint: "List them with `zitadel api ls`, or give a path such as /users/query.",
    next: [{ id: "api:ls", flags: { json: true } }],
  },
  "backend-user-lookup-forbidden": {
    hint: "Name the user by their id instead, which a team admin can act on without reading other users.",
  },
  "backend-user-unreadable": {
    hint: "Name the user by their id instead: a team admin acts on an id without reading other users. Run `user list` to see the users you may read.",
  },
  "backend-path-unknown": {
    hint: "List the paths with `zitadel api ls`.",
    next: [{ id: "api:ls", flags: { json: true } }],
  },
  "backend-insecure-transport": {
    hint: "A credential sent over plain HTTP can be read by anyone on the network between you and {server}. Name the server with https://, or, when that network is one you trust (a container network, a VPN), set ZITADEL_ALLOW_INSECURE_HTTP=1 (exactly 1) in the shell that runs the CLI: a .env file in the folder cannot set it.",
  },
  "backend-preview-unset": {
    hint: "A name has a preview value only once one is set with `--preview`.",
  },
  "backend-rejected": {
    hint: "{rejection}",
  },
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
  "backend-wrong-host": {
    hint: "A project's domain is for the people who sign in to its app. Pass the API's address with --server, or set ZITADEL_URL to it.",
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
  "backend-variable-unset": {
    hint: "Set one with `variable set`.",
  },
  "broken-files": {
    hint: "Fix the files named above, then run the command again; nothing was changed.",
  },
  "bundle-too-large": {},
  "cannot-launch": {
    hint: "Check that the server binary exists and can be run, or reinstall @zitadel/cli.",
    next: [suggestedCommandOf(PM.named("npm").add([`${CliPackage.NAME}@latest`]))],
  },
  "checks-no-app": {
    hint: 'Make the command under "app" in .zitadel/checks.json start your app on the port in PORT, then run the checks again.',
  },
  "checks-no-baseline": {
    hint: "Name a folder that holds the .zitadel/ folder from before the change, or a commit that has it as git:<ref>, such as git:HEAD.",
  },
  "checks-no-browser": {
    hint: "Install Playwright in this directory, then run the checks again. Only an app that draws its own login needs it.",
  },
  "checks-no-configuration": {
    hint: "Run the checks in the directory of a project, or name it with --cwd. Creating a project writes its .zitadel/ folder.",
    next: [{ id: "project:create", flags: { origin: "<url>" } }],
  },
  "checks-no-server": {
    hint: "Start a local server in this directory to see why, then run the checks on it.",
    next: [{ id: "start" }, "{retry}"],
  },
  "checks-unreadable": {
    hint: "Fix the file and run the checks again. A file of a commit cannot be fixed, so compare with another baseline.",
  },
  "client-id-mismatch": {
    hint: "Edit the connection file to change its client id, or run the command without one to reuse it.",
  },
  "connection-exists": {
    hint: "A connection file is yours to keep, so it is never replaced or removed. Remove it to scaffold a fresh one, or keep it and add the provider again to reuse it.",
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
    next: [shellCommand("docker", "version"), "{retry}"],
    details: {
      message:
        "Docker is not reachable ({detail}); managed local runtime commands need Docker, but remote or cloud setup can continue with --server <url>.",
    },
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
  EACCES: {
    hint: "Check file permissions or run with the right user.",
  },
  EALIAS: {
    hint: "Use the file's full name, with no trailing dot or space, no `:` and no short form such as `ZITADE~1`.",
  },
  EEXIST: {
    hint: "A file already exists. Use --force to overwrite or remove it first.",
  },
  ELINK: {
    hint: "Replace the link the message names with a real file or folder inside the project, then run the command again.",
  },
  ELOOP: {
    hint: "Replace one of the links the message names with a real file or folder, then run the command again.",
  },
  ENOENT: {
    hint: "A required file or directory is missing.",
  },
  "env-unreadable": {
    hint: "The file {path} exists but could not be read; fix its permissions or remove it.",
  },
  "environment-file-missing": {},
  "environment-flags-conflict": {
    hint: "--env picks the .env.<name>.local files; --env-file names one file outright.",
  },
  "environment-name-invalid": {
    hint: 'The {source} environment name may use only letters, digits, dot, dash and underscore, may not contain "..", and may not be `local` or end in `.local`. Pass a safe --env or set ZITADEL_ENV.',
  },
  "environment-config-dir-missing": {
    hint: "Set XDG_CONFIG_HOME to a directory you own, then choose the project again.",
  },
  "environment-server-invalid": {
    hint: `Fix or remove ZITADEL_URL in {source}; it must be a URL such as ${SERVER}.`,
  },
  "environment-project-missing": {
    hint: "Consulted, in order: {consulted}. Set {variable} in {file} or the process environment, or create the project.",
    next: [{ id: "project:create", flags: { origin: "<url>", cwd: "{cwd}" } }],
  },
  "environment-variable-missing": {
    hint: "Consulted, in order: {consulted}. Set {variable} in {file} or the process environment.",
  },
  EOUTSIDE: {
    hint: "Name a path inside the project; the CLI does not read or write outside it.",
  },
  EPERM: {
    hint: "Check file permissions or run with the right user.",
  },
  "external-schema": {
    hint: "Its sign-in methods live in the schema at its url, which the server fetches. Edit x-auth-methods there instead.",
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
  "connection-oidc-incomplete": {
    hint: "Describe the connection, e.g. {example}",
  },
  "connection-provider-unknown": {
    hint: "Use one of {known}.",
  },
  "connection-setting-invalid": {
    hint: "Fix {flag} and run the command again.",
  },
  "connection-setting-needs-oidc": {
    hint: `It only applies to connection add ${CUSTOM_PROVIDER}; remove it.`,
  },
  "connection-settings-need-oidc": {
    hint: `They only apply to connection add ${CUSTOM_PROVIDER}; remove them.`,
  },
  "invalid-handle": {
    hint: "A handle must be a single name, without slashes or dots that climb out of its directory.",
  },
  "json-not-object": {},
  "passkey-in-use": {
    hint: "Edit those steps first; login flows are not edited for you. From each step, remove its passkey actions and their transitions. If that leaves a step with no field or sign-in method, delete the step and retarget what points at it. `zitadel deploy --dry-run` checks the edited flow; then run the command again.",
    next: DRY_RUN,
  },
  "password-in-use": {
    hint: `Edit those steps first; login flows are not edited for you. From each step, remove its ${PASSWORD_FIELD} field. If that leaves a step with no field or sign-in method, delete the step and retarget what points at it. \`zitadel deploy --dry-run\` checks the edited flow; then run the command again.`,
    next: DRY_RUN,
  },
  "no-flow-for-schema": {
    hint: "The provider is offered by a flow, and none of the files under .zitadel/flows/ names this schema. Check that the flow's user_schema names the schema's objectType.",
  },
  "no-free-port": {
    hint: "Free a port, or choose one with --port.",
    next: [{ id: "start", flags: { port: 9080 } }],
  },
  "no-provider": {
    hint: `{schema} offers: {offered}. Connections under ${CONFIG_DIRECTORIES.connections}/: {connections}.`,
  },
  "no-sign-in-left": {},
  "not-oidc-connection": {
    hint: "Fix the file, or choose another slug, then run the command again.",
  },
  "not-responding": {
    hint: "No healthy local server responded at {server_url}. Run `zitadel start` to bring it back.",
    next: [{ id: "start" }],
    elsewhere: {
      hint: "No healthy local server responded at {server_url}. It was started in {directory}, so run `zitadel start --cwd {directory}` to bring it back.",
      next: [{ id: "start", flags: { cwd: "{directory}" } }],
      details: {
        suggested_args: [["start", "--cwd", "{directory}"]],
      },
    },
  },
  "not-running": {
    hint: "No local server has been started in this directory or a parent. Run `zitadel start`, or name a server another directory started with --server <url>.",
    running: {
      hint: "No local server has been started in this directory or a parent. The one started in {running_directory} answers at {running_url}: pass --server {running_url} to use it, or run `zitadel start` to give this directory its own.",
    },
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
    hint: 'A password is checked against the user found by the schema\'s identifier. Set "x-identifier" to the property users sign in with, e.g. "email", then run the command again.',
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
    hint: "Stop the process using {server_url}, run `zitadel stop --all` for managed local runtimes, or choose another port.",
    next: [{ id: "stop", flags: { all: true } }, "{alternate}"],
    details: { listeners: "{listeners}" },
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
  "publish-client-secret-missing": {
    hint: "Publish it as a secret with the command below, then deploy again.",
    next: [
      {
        id: "variable:set",
        args: { name: "{variable}" },
        flags: { secret: true, preview: "{preview}" },
      },
    ],
  },
  "publish-client-secret-not-secret": {
    hint: "A client secret must be a secret variable: publish it with the command below.",
    next: [
      {
        id: "variable:set",
        args: { name: "{variable}" },
        flags: { secret: true, preview: "{preview}" },
      },
    ],
  },
  "publish-connection-id-is-secret": {
    hint: "The client id must be a plain variable the engine can read back: publish it with the command below, without --secret.",
    next: [
      {
        id: "variable:set",
        args: { name: "{variable}" },
        flags: { secret: false, preview: "{preview}" },
      },
    ],
  },
  "publish-connection-id-missing": {
    hint: "Publish it with the command below, then deploy again.",
    next: [
      {
        id: "variable:set",
        args: { name: "{variable}" },
        flags: { secret: false, preview: "{preview}" },
      },
    ],
  },
  "publish-connection-secret-missing": {
    hint: "Publish it with the command below, then deploy again.",
    next: [
      {
        id: "variable:set",
        args: { name: "{variable}" },
        flags: { secret: true, preview: "{preview}" },
      },
    ],
  },
  "publish-connection-secret-not-secret": {
    hint: "The client secret must be a secret variable: publish it with the command below.",
    next: [
      {
        id: "variable:set",
        args: { name: "{variable}" },
        flags: { secret: true, preview: "{preview}" },
      },
    ],
  },
  "publish-credentials-share-variable": {
    hint: "Give each its own variable: a plain one for the client id, a secret one for the client secret.",
  },
  "publish-release-body-invalid": {},
  "publish-literal-secret": {
    hint: 'Publish a secret with the command below and reference it as "${{ NAME }}".',
    next: [{ id: "variable:set", args: { name: "NAME" }, flags: { secret: true } }],
  },
  "publish-literal-secret-newer-key": {
    hint: 'Publish a secret with the command below and reference it as "${{ NAME }}". A key a newer Zitadel server added needs a CLI as new as the server.',
    next: [{ id: "variable:set", args: { name: "NAME" }, flags: { secret: true } }],
  },
  "publish-validation-failed": {
    hint: "Fix the files named above and rerun; no changes were made.",
  },
  "publish-validation-failed-newer-key": {
    hint: "Fix the files named above and rerun; no changes were made. A key a newer Zitadel server added needs a CLI as new as the server.",
  },
  "record-malformed": {
    hint: "Run `zitadel reset --force`, then `zitadel start`.",
    next: [{ id: "reset", flags: { force: true } }, { id: "start" }],
    elsewhere: {
      hint: "Reset the local runtime, then start it again, each with the --cwd of the directory that holds it.",
      next: [
        { id: "reset", flags: { force: true, cwd: "{directory}" } },
        { id: "start", flags: { cwd: "{directory}" } },
      ],
      details: {
        suggested_args: [
          ["reset", "--force", "--cwd", "{directory}"],
          ["start", "--cwd", "{directory}"],
        ],
      },
    },
  },
  "record-unreadable": {
    hint: "Check that {path} and its directory are readable by you.",
  },
  "reference-alias": {
    hint: "Use the file's full name, with no trailing dot or space and no `:`.",
  },
  "reference-outside-project": {
    hint: "Keep referenced files inside the project, next to the file that references them; a symlink on the way must resolve inside the project too.",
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
  "server-exited": {
    hint: "Inspect the local runtime logs, then retry after fixing the startup error.",
    next: [{ id: "logs" }, { id: "reset", flags: { force: true } }],
  },
  "server-unready": {
    hint: "Inspect the local runtime logs, then reset the local runtime if needed.",
    next: [{ id: "logs" }, { id: "reset", flags: { force: true } }],
  },
  "server-start-left-running": {
    hint: "Inspect the local runtime process and stop it manually, then rerun `zitadel start`.",
    next: [
      { id: "logs" },
      { id: "reset", flags: { force: true } },
      { id: "stop", flags: { all: true } },
    ],
  },
  "existing-server-did-not-stop": {
    hint: "Stop the existing local runtime manually, then rerun start.",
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
  "sign-in-insecure-transport": {
    hint: "A sign-in sent over plain HTTP can be read by anyone on the network between you and {server}, and its tokens used. Name the server with https://, or, when that network is one you trust (a container network, a VPN), set ZITADEL_ALLOW_INSECURE_HTTP=1 (exactly 1) in the shell that runs the CLI: a .env file in the folder cannot set it.",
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
    hint: "An applied connection keeps its issuer, and the server compares it exactly, so even a trailing slash names another provider. Choose another slug for this connection, then move the schemas and flows that name the old one to it.",
  },
  "slug-taken-by-catalog-file": {
    hint: "Rename or remove that file, then run the command again.",
  },
  "slug-taken-by-file": {
    hint: "Rename or remove that file, or choose another slug, then run the command again.",
  },
  "slug-taken-elsewhere": {
    hint: "Point it at the provider if it is that connection. Otherwise change its slug, in the file and in the schemas and flows that name it, then run the command again.",
  },
  "sso-action-collision": {
    hint: 'Rename the action "{action}" on step "{step}" (and its transition), then run connection add again.',
  },
  "sso-lossy-rename": {
    hint: 'Remove purpose and action from the transition "{transition}" on step "{step}", then run connection add again.',
  },
  "sso-rename-to-action": {
    hint: 'Rename the action "{action}" on step "{step}" (and its transition), then run connection add again.',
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
    hint: "This command edits that region, and it is not the shape it edits. Fix it against the dialect in .zitadel/meta/, then run the command again.",
  },
  "unusable-setting": {
    hint: "Fix it in that file, or choose another slug.",
  },
  "question-unconfirmed": {
    hint: "Ask a person first: {question} Pass --force only once they agree.",
    next: ["{retry}"],
  },
  "question-invalid": {
    next: ["{retry}"],
  },
  "question-unanswered": {
    next: ["{retry}"],
  },
  "question-unanswered-example": {
    hint: "For example: {retry}",
    next: ["{retry}"],
  },
  "question-unanswered-flag": {
    hint: "Pass {flag}.",
    next: ["{retry}"],
  },
  "question-unanswered-flag-example": {
    hint: "Pass {flag}. For example: {retry}",
    next: ["{retry}"],
  },
  "question-unanswered-stdin": {
    hint: "Pipe it in on stdin.",
    next: ["{retry}"],
  },
  "question-unanswered-stdin-example": {
    hint: "Pipe it in on stdin. For example: {retry}",
    next: ["{retry}"],
  },
  "question-unanswered-flag-or-stdin": {
    hint: "Pass {flag}, or pipe it in on stdin.",
    next: ["{retry}"],
  },
  "question-unanswered-flag-or-stdin-example": {
    hint: "Pass {flag}, or pipe it in on stdin. For example: {retry}",
    next: ["{retry}"],
  },
  "secret-unanswered": {
    hint: "It is never a flag: that would put it in shell history, a process listing and CI logs.",
    next: ["{retry}"],
  },
  "secret-unanswered-example": {
    hint: "It is never a flag: that would put it in shell history, a process listing and CI logs. For example: {retry}",
    next: ["{retry}"],
  },
  "secret-unanswered-stdin": {
    hint: "Pipe it in on stdin. It is never a flag: that would put it in shell history, a process listing and CI logs.",
    next: ["{retry}"],
  },
  "secret-unanswered-stdin-example": {
    hint: "Pipe it in on stdin. It is never a flag: that would put it in shell history, a process listing and CI logs. For example: {retry}",
    next: ["{retry}"],
  },
  "project-secret-invalid": {
    hint: "Restore .zitadel/secret from a copy, or remove it and run `zitadel doctor --fix`.",
  },
  "json-not-an-object": {
    hint: "Make the root of {path} a JSON object, then run the command again.",
  },
  "folder-not-a-folder": {
    hint: "Remove or rename {path}, which is a file where a folder is needed, then run the command again.",
  },
  "folder-entry-unsupported": {
    hint: "Remove {path} or replace it with a regular file or folder, then run the command again.",
  },
  "not-a-directory": {
    hint: "Remove or rename {path}, which is a file where a directory is needed, then run the command again.",
  },
  "upgrade-install-failed": {
    hint: "{problem}. Nothing else changed; fix that and rerun.",
    next: ["{install}", "{retry}"],
  },
  "upgrade-release-lookup-failed": {
    hint: "Check the connection to the npm registry, and that it serves this release's dist-tag, then rerun.",
    next: ["{retry}"],
  },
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
} satisfies Readonly<
  Record<
    "EACCES" | "EALIAS" | "EEXIST" | "ELINK" | "ELOOP" | "ENOENT" | "EOUTSIDE" | "EPERM",
    Advice
  >
> &
  Wordings<LibReason>;

/**
 * `template` with every `{name}` in it filled: a string that is one placeholder
 * takes the value as it is, any other string takes it as text, and a key whose
 * value is absent is left out.
 *
 * @param template - A row's commands or details.
 * @param values - What the placeholders are filled from.
 * @returns The same shape, filled.
 */
function filled(template: unknown, values: Placeholders): unknown {
  if (typeof template === "string") {
    const whole = WHOLE_PLACEHOLDER.exec(template)?.[1];

    return whole === undefined ? interpolate(template, values) : values[whole];
  }
  if (Array.isArray(template)) {
    return template.map((item) => {
      return filled(item, values);
    });
  }
  if (isObject(template)) {
    return Object.fromEntries(
      Object.entries(template).flatMap(([key, value]) => {
        const result = filled(value, values);

        return result === undefined ? [] : [[key, result]];
      }),
    );
  }

  return template;
}

/**
 * A failure with the advice for it.
 *
 * @param failure - The failure as the CLI reports it, without advice.
 * @param advice - The row for its reason.
 * @param facts - What the placeholders are filled from.
 * @param details - The details the report shows.
 * @param paths - The facts a hint or a shell command quotes, as paths.
 * @returns The failure with its hint and next commands.
 */
function advised(
  failure: ZitadelError,
  advice: Advice,
  facts: Placeholders,
  details: unknown,
  paths: readonly string[] = [],
): ZitadelError {
  const text = {
    ...Object.fromEntries(
      Object.entries(facts).map(([name, value]) => {
        return [name, Array.isArray(value) ? value.join(", ") || "none" : value];
      }),
    ),
    ...Object.fromEntries(
      paths.flatMap((name) => {
        const value = facts[name];

        return typeof value === "string" ? [[name, Cmd.quote(value)]] : [];
      }),
    ),
  };
  const hint = advice.hint === undefined ? "" : interpolate(advice.hint, text);
  const steps = advice.next?.flatMap((step) => {
    const value = filled(step, typeof step === "string" ? text : facts);

    return value === undefined ? [] : [value as Suggested];
  });
  const next = steps?.length === 0 ? undefined : steps;
  const added = filled(advice.details, facts);
  const shown = isObject(details) ? { ...details, ...(isObject(added) ? added : {}) } : details;

  return new ZitadelError(failure.code, failure.message, {
    ...(hint === "" ? {} : { hint }),
    ...(next === undefined ? {} : { nextCommands: next }),
    ...(shown === undefined || (isObject(shown) && Object.keys(shown).length === 0)
      ? {}
      : { details: shown }),
  });
}

/**
 * A failure with the CLI's advice, or what was thrown as it was.
 *
 * Two things carry advice: a lib error, by its reason, and a file-system
 * error, by its errno. Everything else is reported as it states itself. A
 * local-server failure that names its folder keeps that folder out of the
 * report's details, and takes its row's `elsewhere` when the folder is not the
 * run's.
 *
 * @param error - What was thrown.
 * @param cwd - The folder the run acts on.
 * @returns The error with its hint and next commands, or `error` itself.
 */
export function wordedError(error: unknown, cwd?: string): unknown {
  if (error instanceof ZitadelLibError) {
    const row = Object.hasOwn(WORDINGS, error.reason) ? WORDINGS[error.reason] : undefined;
    if (row === undefined) {
      return error;
    }
    const local = error instanceof LocalServerError && cwd !== undefined;
    const failure = toZitadelError(error);
    const { directory, running_url: runningUrl } = error.details;
    const elsewhere = local && typeof directory === "string" && resolve(directory) !== resolve(cwd);
    const advice = {
      ...row,
      ...(local && typeof runningUrl === "string" ? row.running : {}),
      ...(elsewhere ? row.elsewhere : {}),
    };
    const { directory: _folder, ...withoutFolder } = error.details;

    return advised(
      failure,
      advice,
      { ...error.details, ...error.adviceFacts, ...error.runFacts, message: error.message },
      local ? withoutFolder : failure.details,
      local ? ["directory", "path", "running_directory"] : [],
    );
  }
  if (error instanceof Error && "code" in error && typeof error.code === "string") {
    const advice = Object.hasOwn(WORDINGS, error.code) ? WORDINGS[error.code] : undefined;
    if (advice === undefined) {
      return error;
    }
    const failure = toZitadelError(error);

    return advised(failure, advice, {}, failure.details);
  }

  return error;
}
