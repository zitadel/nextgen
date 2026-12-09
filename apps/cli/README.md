# @zitadel/cli

Scaffolds Zitadel auth (login, register, profile, middleware/proxy) into a Next.js, Nuxt, SvelteKit, SolidStart, Qwik Router, TanStack Start, React, Vue, Angular, Solid, Svelte, or Qwik app.

```sh
npx @zitadel/cli@latest start
npx @zitadel/cli@latest setup --server local
```

Use an exact version (`npx @zitadel/cli@0.1.0`) in bug reports and automation
when reproducibility matters.

> **Preview.** This is the **next-generation Zitadel**, a ground-up rewrite of the platform. It is distinct from the established Zitadel at [github.com/zitadel/zitadel](https://github.com/zitadel/zitadel). APIs and CLI flags will change: until 1.0.0, a breaking change ships in a minor version, and its release note marks it **Breaking:**.

## Requirements

- Node from the supported range in `package.json#engines` (currently ≥ 24)
- Docker only when using the optional Docker runtime backend
- An app in one of the supported frameworks, or an empty directory where
  setup can scaffold one

## Quickstart

```sh
mkdir my-app
cd my-app
npx @zitadel/cli@latest doctor
npx @zitadel/cli@latest start
npx @zitadel/cli@latest setup --server local
npm run dev
```

`start` runs the `@zitadel/server` npm binary by default and stores runtime data
under `.zitadel/local/` (SQLite by default). Remote-server setup can use
`--server <url>` without starting a local runtime. Use `--runtime docker`,
`--image`, or `ZITADEL_LOCAL_IMAGE` for advanced Docker backend debugging.
`start` also creates a local admin, `admin@zitadel.localhost`, and ends by
printing a one-time sign-in link for the management console.
`setup --server local` creates a project on that local server, asks which
framework to scaffold when the directory is fresh, writes the app into the
current directory, and scaffolds the framework's
idiomatic auth routes plus the proxy layer — for Next.js that means
`app/login`, `app/register`, `app/profile`, and `proxy.ts` for Next 16+ or
`middleware.ts` for older versions; other frameworks get their equivalents
from the same patcher system. In a pre-existing app, setup derives the
embedding posture from the app instead of assuming a fresh skeleton: the
scaffolded pages take the `variant="widget"` posture inside your app's own
shell, recorded in the scaffold manifest and verified by `doctor`. Fresh
scaffolds also replace the starter home page with a redirect to `/login`.
Against a local server started with the default platform bootstrap, setup also
attaches the new project to the local admin's team, so the project is owned
from the start and `zitadel claim` reports it as already owned. If you opted
out with `NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT=false`, there is no local admin
and the project has no owning team; that server cannot claim projects.
Setup writes `.env.local`, `.env.development.local` and `.zitadel/`, and installs
dependencies with the detected package manager. Pass `--skip-install` to install
them yourself. The project's default user schema and login flow come from
versioned local defaults; setup writes editable copies into
`.zitadel/schemas/default-human-user.json` and
`.zitadel/flows/default-login.json`, and its first deploy publishes them.
Open the dev server URL printed by your framework, register a user, log out,
log back in, and end on the signed-in profile page. That user is an end user
of your app. The management console is a separate sign-in: run
`zitadel console` for a fresh one-time link as the local admin.

For a reproducible tester report, use the exact version from the GitHub
Release:

```sh
npx @zitadel/cli@0.1.0 doctor
npx @zitadel/cli@0.1.0 start
npx @zitadel/cli@0.1.0 setup --server local
```

The default project flow supports password registration/login, passkey
registration/login, and optional passkey setup after password registration.
Users who skip passkey setup can still sign in with password; users who add a
passkey can sign in with either credential.

Repo config is authoritative: edit `zitadel.json`, `.zitadel/schemas/*.json`,
`.zitadel/flows/*.json`, or `.zitadel/branding/` (a `branding.json` descriptor
plus a `login.liquid` LiquidJS template), then run `zitadel deploy`
(`--dry-run` previews it). Server-provisioned defaults remain a fallback for non-CLI
project creation, but CLI-created projects are authored from local files first.
Login templates are supported: scaffold them with the `branding eject` command
(`--design centered|minimal`); setup never does;
every edit publishes a new immutable branding revision and the login serves
the newest one. Flows work the same way: every edit publishes a new immutable
flow revision, and the deployed release pins it. A page that pins `flow-name`
gets that flow's pinned revision. A page without a pin gets the newest unscoped
flow the release pins, whatever its name, so revising a flow can make it the
default.

For agent scripts, pass `--non-interactive --json` and capture stdout and stderr
separately. The CLI contract is one parseable JSON object on stdout; terminals
and agent UIs may display stderr package-manager progress together with stdout.

## Other commands

- `zitadel claim`: claim the project to make it permanent (opens the claim
  page, polls for completion; the claim then shows in `setup`, `status`, and
  `doctor`)
- `zitadel console`: print a fresh one-time sign-in link for the local
  console as `admin@zitadel.localhost` and open it in a browser
  (`--no-open` prints the link only)
- `zitadel doctor`: verify the CLI's version, the local runtime and generated
  project files (including scaffold drift and dependency-version alignment),
  grouped by category; `-v` lists every check
- `zitadel upgrade`: move the project's exactly-pinned `@zitadel/*` packages to
  the latest release and refresh generated files (`--dry-run` previews only)
- `zitadel status`: summarise the local runtime and project
- `zitadel deploy`: build a release from `.zitadel/` and deploy it to the
  project's primary origins (`--dry-run` validates and previews only)
- `zitadel pull`: rebuild `.zitadel/` from the revisions a released snapshot
  pins — the inverse of deploy — for `latest`, a release id, or a deployment id
- `zitadel branding eject`: scaffold an editable login template from a design
- `zitadel schema list`: list the project's user schemas
- `zitadel variable set|get|list|rm`: manage the project's variables and secrets
  (`--preview` for a preview override); `zitadel variable resolve` shows what a
  deployment froze, the live one by default
- `zitadel origin add|list|rm`: manage the origin patterns the project admits
  (`--kind primary|preview`)
- `zitadel eject`: remove what setup wrote (alias: `zitadel uninstall`)
- `zitadel start|stop|logs|reset`: manage the local runtime

The full agent-facing contract (JSON envelope, posture rules, claim flow,
doctor repair) is [`SKILL.md`](https://github.com/zitadel/nextgen/blob/main/apps/cli/skills/zitadel-cli/SKILL.md),
which ships in this package.

## Reference

<details>
<summary>Full command reference</summary>

<!-- commands -->
* [`zitadel api [OPERATION]`](#zitadel-api-operation)
* [`zitadel api ls [FILTER]`](#zitadel-api-ls-filter)
* [`zitadel application create`](#zitadel-application-create)
* [`zitadel application get ID`](#zitadel-application-get-id)
* [`zitadel application list`](#zitadel-application-list)
* [`zitadel auth-method passkey disable`](#zitadel-auth-method-passkey-disable)
* [`zitadel auth-method passkey enable`](#zitadel-auth-method-passkey-enable)
* [`zitadel auth-method password disable`](#zitadel-auth-method-password-disable)
* [`zitadel auth-method password enable`](#zitadel-auth-method-password-enable)
* [`zitadel auth-method sso disable`](#zitadel-auth-method-sso-disable)
* [`zitadel auth-method sso enable`](#zitadel-auth-method-sso-enable)
* [`zitadel autocomplete`](#zitadel-autocomplete)
* [`zitadel branding eject`](#zitadel-branding-eject)
* [`zitadel branding get ID`](#zitadel-branding-get-id)
* [`zitadel branding list`](#zitadel-branding-list)
* [`zitadel claim`](#zitadel-claim)
* [`zitadel commands`](#zitadel-commands)
* [`zitadel console`](#zitadel-console)
* [`zitadel deploy`](#zitadel-deploy)
* [`zitadel deployment create`](#zitadel-deployment-create)
* [`zitadel deployment get DEPLOYMENT_ID`](#zitadel-deployment-get-deployment_id)
* [`zitadel deployment list`](#zitadel-deployment-list)
* [`zitadel deployment rollback [DEPLOYMENT_ID]`](#zitadel-deployment-rollback-deployment_id)
* [`zitadel doctor`](#zitadel-doctor)
* [`zitadel eject`](#zitadel-eject)
* [`zitadel env`](#zitadel-env)
* [`zitadel env add NAME`](#zitadel-env-add-name)
* [`zitadel env list`](#zitadel-env-list)
* [`zitadel event get ID`](#zitadel-event-get-id)
* [`zitadel event list`](#zitadel-event-list)
* [`zitadel flow-definition get FLOW`](#zitadel-flow-definition-get-flow)
* [`zitadel flow-definition list`](#zitadel-flow-definition-list)
* [`zitadel help`](#zitadel-help)
* [`zitadel idp create`](#zitadel-idp-create)
* [`zitadel idp get ID`](#zitadel-idp-get-id)
* [`zitadel idp list`](#zitadel-idp-list)
* [`zitadel invitation cancel [INVITATION_ID]`](#zitadel-invitation-cancel-invitation_id)
* [`zitadel invitation create`](#zitadel-invitation-create)
* [`zitadel invitation get INVITATION_ID`](#zitadel-invitation-get-invitation_id)
* [`zitadel invitation list`](#zitadel-invitation-list)
* [`zitadel login`](#zitadel-login)
* [`zitadel logout`](#zitadel-logout)
* [`zitadel logs`](#zitadel-logs)
* [`zitadel origin add PATTERN`](#zitadel-origin-add-pattern)
* [`zitadel origin list`](#zitadel-origin-list)
* [`zitadel origin rm PATTERN`](#zitadel-origin-rm-pattern)
* [`zitadel personal-access-token create`](#zitadel-personal-access-token-create)
* [`zitadel personal-access-token list`](#zitadel-personal-access-token-list)
* [`zitadel personal-access-token revoke [TOKEN_ID]`](#zitadel-personal-access-token-revoke-token_id)
* [`zitadel platform session get ID`](#zitadel-platform-session-get-id)
* [`zitadel platform session list`](#zitadel-platform-session-list)
* [`zitadel platform session revoke ID`](#zitadel-platform-session-revoke-id)
* [`zitadel platform team create`](#zitadel-platform-team-create)
* [`zitadel platform team deactivate ID`](#zitadel-platform-team-deactivate-id)
* [`zitadel platform team get ID`](#zitadel-platform-team-get-id)
* [`zitadel platform team list`](#zitadel-platform-team-list)
* [`zitadel platform team update ID`](#zitadel-platform-team-update-id)
* [`zitadel platform user create`](#zitadel-platform-user-create)
* [`zitadel platform user delete ID`](#zitadel-platform-user-delete-id)
* [`zitadel platform user get ID`](#zitadel-platform-user-get-id)
* [`zitadel platform user list`](#zitadel-platform-user-list)
* [`zitadel platform user update ID`](#zitadel-platform-user-update-id)
* [`zitadel policy get POLICY`](#zitadel-policy-get-policy)
* [`zitadel policy list`](#zitadel-policy-list)
* [`zitadel policy test [POLICY]`](#zitadel-policy-test-policy)
* [`zitadel preview`](#zitadel-preview)
* [`zitadel preview list`](#zitadel-preview-list)
* [`zitadel preview rm URL`](#zitadel-preview-rm-url)
* [`zitadel project get ID`](#zitadel-project-get-id)
* [`zitadel project list`](#zitadel-project-list)
* [`zitadel project update ID`](#zitadel-project-update-id)
* [`zitadel project use [PROJECT_ID]`](#zitadel-project-use-project_id)
* [`zitadel pull [TARGET]`](#zitadel-pull-target)
* [`zitadel release create`](#zitadel-release-create)
* [`zitadel release get ID`](#zitadel-release-get-id)
* [`zitadel release list`](#zitadel-release-list)
* [`zitadel release revoke RELEASE_ID`](#zitadel-release-revoke-release_id)
* [`zitadel reset`](#zitadel-reset)
* [`zitadel resources`](#zitadel-resources)
* [`zitadel role-assignment create`](#zitadel-role-assignment-create)
* [`zitadel role-assignment delete ID`](#zitadel-role-assignment-delete-id)
* [`zitadel role-assignment get ID`](#zitadel-role-assignment-get-id)
* [`zitadel role-assignment list`](#zitadel-role-assignment-list)
* [`zitadel schema get SCHEMA`](#zitadel-schema-get-schema)
* [`zitadel schema list`](#zitadel-schema-list)
* [`zitadel search`](#zitadel-search)
* [`zitadel session get ID`](#zitadel-session-get-id)
* [`zitadel session list`](#zitadel-session-list)
* [`zitadel session revoke ID`](#zitadel-session-revoke-id)
* [`zitadel settings oauth enable`](#zitadel-settings-oauth-enable)
* [`zitadel setup`](#zitadel-setup)
* [`zitadel skills add`](#zitadel-skills-add)
* [`zitadel start`](#zitadel-start)
* [`zitadel status`](#zitadel-status)
* [`zitadel stop`](#zitadel-stop)
* [`zitadel team create`](#zitadel-team-create)
* [`zitadel team deactivate ID`](#zitadel-team-deactivate-id)
* [`zitadel team get ID`](#zitadel-team-get-id)
* [`zitadel team list`](#zitadel-team-list)
* [`zitadel team update ID`](#zitadel-team-update-id)
* [`zitadel tests add`](#zitadel-tests-add)
* [`zitadel uninstall`](#zitadel-uninstall)
* [`zitadel upgrade`](#zitadel-upgrade)
* [`zitadel user create`](#zitadel-user-create)
* [`zitadel user delete ID`](#zitadel-user-delete-id)
* [`zitadel user get ID`](#zitadel-user-get-id)
* [`zitadel user list`](#zitadel-user-list)
* [`zitadel user update ID`](#zitadel-user-update-id)
* [`zitadel variable get NAME`](#zitadel-variable-get-name)
* [`zitadel variable list`](#zitadel-variable-list)
* [`zitadel variable resolve [DEPLOYMENT_ID]`](#zitadel-variable-resolve-deployment_id)
* [`zitadel variable rm NAME`](#zitadel-variable-rm-name)
* [`zitadel variable set NAME [VALUE]`](#zitadel-variable-set-name-value)
* [`zitadel version`](#zitadel-version)
* [`zitadel which`](#zitadel-which)

## `zitadel api [OPERATION]`

Call any operation of the Zitadel API, with this project's server and project secret.

```
USAGE
  $ zitadel api [OPERATION...] [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [-f] [--telemetry] [-X
    GET|POST|PUT|PATCH|DELETE] [-F <value>...] [--file <value>] [--paginate]

ARGUMENTS
  [OPERATION...]  An operationId (queryUsers) or a path (/users/query), then the path parameters. Omit it to choose one.

FLAGS
  -F, --field=<value>...                  A field: name=value, or name:=json for JSON, typed by the operation's schema.
                                          A query parameter's name sets it; any other name is a dot path into the body.
                                          Repeatable.
  -X, --method=GET|POST|PUT|PATCH|DELETE  The HTTP method, to choose among a path's operations.
  -c, --cwd=<value>                       Project directory to operate on.
  -e, --env=<value>                       Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the
                                          hosting platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                             Call an operation that deletes, revokes or rolls back without the confirmation
                                          prompt. Required when non-interactive.
  -n, --non-interactive                   Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>                    Override the resolved server URL.
  -v, --verbose                           Verbose logging.
      --[no-]color                        Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are
                                          honored too.
      --debug                             Debug logging.
      --dry-run                           Preview without mutating files or the platform.
      --env-file=<value>                  Read ZITADEL_* values from this file ahead of the process environment. A
                                          relative path is read from the current directory, not from --cwd. Cannot be
                                          combined with --env.
      --file=<value>                      Read the JSON body from a file, or from stdin with -. --field lays over it.
      --input=<value>                     The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are
                                          flag names; positional arguments go under "args". Only the global flags may
                                          stand beside it.
      --paginate                          Follow next_page_token to the last page, and answer with every page's items in
                                          one list.
      --project=<project-id>              Act on this project instead of the one the folder is linked to. The folder's
                                          project secret is sent only to its own project; any other is acted on as you,
                                          with your sign-in or with ZITADEL_TOKEN.
      --[no-]telemetry                    Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Call any operation of the Zitadel API, with this project's server and project secret.

EXAMPLES
  $ zitadel api queryUsers -F limit=5

  $ zitadel api getUser user_01JZ8Y3V4Q0K7N2M5P6R8S9T0W

  $ zitadel api updateUser user_01JZ8Y3V4Q0K7N2M5P6R8S9T0W -F attributes.age=1

  $ zitadel api /users/user_01JZ8Y3V4Q0K7N2M5P6R8S9T0W/passkeys --json

  $ zitadel api listEvents -F category=auth --paginate --json

  $ zitadel api createTeam -F name=Support --dry-run

  $ zitadel api createTeam --file - < team.json
```

## `zitadel api ls [FILTER]`

List the operations of the Zitadel API that the api command calls.

```
USAGE
  $ zitadel api ls [FILTER] [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [--telemetry] [--tag <value>] [--fields <value>] [--plain]

ARGUMENTS
  [FILTER]  Only operations whose id, path, summary or tag contains this text.

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --fields=<value>   Fields to show and to return under --json, comma-separated dot-paths (e.g.
                         id,attributes.email). Defaults to the command's own columns.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --plain            Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --tag=<value>      Only the operations of this part of the API (Users, Teams, …).
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List the operations of the Zitadel API that the api command calls.

EXAMPLES
  $ zitadel api ls

  $ zitadel api ls passkey

  $ zitadel api ls --tag Users --json

  $ zitadel api ls --json | jq -r '.data.operations[] | select(.command == null) | .id'
```

## `zitadel application create`

Declare a web Application and confidential Client in the project (then set the secret and deploy).

```
USAGE
  $ zitadel application create [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e <value>]
    [--env-file <value>] [--dry-run] [--telemetry] [--name <value>] [--preset web|spa|native] [--redirect-uri
    <value>...] [--origin <value>...]

FLAGS
  -c, --cwd=<value>              Project directory to operate on.
  -e, --env=<value>              Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                                 platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive          Disable prompts. Required when scripting or running as an agent.
  -v, --verbose                  Verbose logging.
      --[no-]color               Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored
                                 too.
      --debug                    Debug logging.
      --dry-run                  Preview without mutating files or the platform.
      --env-file=<value>         Read ZITADEL_* values from this file ahead of the process environment. A relative path
                                 is read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>            The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag
                                 names; positional arguments go under "args". Only the global flags may stand beside it.
      --name=<value>             Product name for the Application.
      --origin=<value>...        Allowed browser origin; spa only when available (repeatable).
      --preset=<option>          Client kind (website backend; spa and native are coming soon).
                                 <options: web|spa|native>
      --redirect-uri=<value>...  Sign-in callback URL (repeatable).
      --[no-]telemetry           Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Declare a web Application and confidential Client in the project (then set the secret and deploy).

EXAMPLES
  $ zitadel application create --name "Acme Dashboard" --preset web --redirect-uri http://localhost:3000/auth/callback
```

## `zitadel application get ID`

Get one application by id.

```
USAGE
  $ zitadel application get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  ID  application id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one application by id.

EXAMPLES
  $ zitadel application get <id>

  $ zitadel application get <id> --json
```

## `zitadel application list`

List applications.

```
USAGE
  $ zitadel application list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--limit <value>] [-a | --page-token <value>]
    [--fields <value>] [--filter <value>...] [--sort <value>] [--plain]

FLAGS
  -a, --all                   Fetch every page instead of one.
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --filter=<value>...     Filter as field=operation:value (operation defaults to equals). Fields: slug
                              (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater
                              _than_or_equal), created_at (equals|not_equals|contains|not_contains|less_than|less_than_o
                              r_equal|greater_than|greater_than_or_equal).
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>         Page size (server default 20, max 100).
      --page-token=<value>    Continue from a previous page's next_page_token.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --sort=<value>          Sort as field:direction (asc|desc). Fields: slug, created_at.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List applications.

EXAMPLES
  $ zitadel application list --json

  $ zitadel application list --all --json

  $ zitadel application list --filter slug=equals:<value> --sort slug:desc
```

## `zitadel auth-method passkey disable`

Disable passkey sign-in for a user schema.

```
USAGE
  $ zitadel auth-method passkey disable [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--project <project-id>] [--dry-run] [--telemetry] [--schema <value>] [-f]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -f, --force                 Disable the schema's last way to sign in. Its users can then only be managed through the
                              API.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --schema=<value>        User schema to change, by file name or objectType. Required when the project has more than
                              one.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Disable passkey sign-in for a user schema.

EXAMPLES
  $ zitadel auth-method passkey disable

  $ zitadel auth-method passkey disable --schema customers
```

## `zitadel auth-method passkey enable`

Enable passkey sign-in for a user schema.

```
USAGE
  $ zitadel auth-method passkey enable [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--project <project-id>] [--dry-run] [--telemetry] [--schema <value>]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --schema=<value>        User schema to change, by file name or objectType. Required when the project has more than
                              one.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Enable passkey sign-in for a user schema.

EXAMPLES
  $ zitadel auth-method passkey enable

  $ zitadel auth-method passkey enable --schema customers
```

## `zitadel auth-method password disable`

Disable password sign-in for a user schema.

```
USAGE
  $ zitadel auth-method password disable [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--project <project-id>] [--dry-run] [--telemetry] [--schema <value>] [-f]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -f, --force                 Disable the schema's last way to sign in. Its users can then only be managed through the
                              API.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --schema=<value>        User schema to change, by file name or objectType. Required when the project has more than
                              one.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Disable password sign-in for a user schema.

EXAMPLES
  $ zitadel auth-method password disable

  $ zitadel auth-method password disable --schema customers
```

## `zitadel auth-method password enable`

Enable password sign-in for a user schema.

```
USAGE
  $ zitadel auth-method password enable [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--project <project-id>] [--dry-run] [--telemetry] [--schema <value>]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --schema=<value>        User schema to change, by file name or objectType. Required when the project has more than
                              one.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Enable password sign-in for a user schema.

EXAMPLES
  $ zitadel auth-method password enable

  $ zitadel auth-method password enable --schema customers
```

## `zitadel auth-method sso disable`

Remove an identity provider from a user schema.

```
USAGE
  $ zitadel auth-method sso disable [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--project <project-id>] [--dry-run] [--telemetry] [--schema <value>] [-f] [--provider <value>]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -f, --force                 Disable the schema's last way to sign in. Its users can then only be managed through the
                              API.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --provider=<value>      Identity provider to remove.
      --schema=<value>        User schema to change, by file name or objectType. Required when the project has more than
                              one.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Remove an identity provider from a user schema.

EXAMPLES
  $ zitadel auth-method sso disable --provider google

  $ zitadel auth-method sso disable --provider google --schema customers
```

## `zitadel auth-method sso enable`

Add an identity provider to a user schema.

```
USAGE
  $ zitadel auth-method sso enable [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [--telemetry] [--schema <value>] [--provider
    google|custom] [--slug <value>] [--display-name <value>] [--issuer <value>] [--scopes <value>] [--client-id <value>]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --client-id=<value>     Client id of the application registered with the provider.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --display-name=<value>  Name shown on the custom connection's sign-in button.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --issuer=<value>        Issuer URL of the custom provider. Its endpoints are found by OIDC discovery.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --provider=<option>     Identity provider to enable, or "custom" for a custom OpenID Connect (OIDC) provider.
                              <options: google|custom>
      --schema=<value>        User schema to change, by file name or objectType. Required when the project has more than
                              one.
      --scopes=<value>        Scopes the custom connection requests, separated by spaces or commas. Must include openid.
                              Default: openid profile email.
      --slug=<value>          Name of the custom connection. Schemas and flows refer to it by this.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Add an identity provider to a user schema.

EXAMPLES
  $ zitadel auth-method sso enable --provider google

  $ zitadel auth-method sso enable --provider google --schema customers

  $ zitadel auth-method sso enable --provider google --client-id 1234-abc.apps.googleusercontent.com --non-interactive < secret.txt

  $ zitadel auth-method sso enable --provider custom --slug acme-sso --display-name 'Acme SSO' --issuer https://sso.acme.example

  $ zitadel auth-method sso enable --provider custom --slug acme-sso --display-name 'Acme SSO' --issuer https://sso.acme.example --scopes 'openid profile email groups' --client-id abc123 --non-interactive < secret.txt
```

## `zitadel autocomplete`

Display autocomplete installation instructions.

```
USAGE
  $ zitadel autocomplete [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--telemetry] [-r]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -r, --refresh-cache    Refresh cache (ignores displaying instructions).
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Display autocomplete installation instructions.
```

## `zitadel branding eject`

Take ownership of the login template: scaffold .zitadel/branding/ from a shipped design.

```
USAGE
  $ zitadel branding eject [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--dry-run]
    [--telemetry] [-f] [--design <value>]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -f, --force            Overwrite an existing branding file.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --design=<value>   Design to start from: centered or minimal (default: centered).
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Take ownership of the login template: scaffold .zitadel/branding/ from a shipped design.
```

## `zitadel branding get ID`

Get one branding revision by id.

```
USAGE
  $ zitadel branding get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  ID  branding revision id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one branding revision by id.

EXAMPLES
  $ zitadel branding get <id>

  $ zitadel branding get <id> --json
```

## `zitadel branding list`

List branding revisions.

```
USAGE
  $ zitadel branding list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--limit <value>] [-a | --page-token <value>]
    [--fields <value>] [--plain]

FLAGS
  -a, --all                   Fetch every page instead of one.
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>         Page size (server default 20, max 100).
      --page-token=<value>    Continue from a previous page's next_page_token.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List branding revisions.

EXAMPLES
  $ zitadel branding list --json

  $ zitadel branding list --all --json
```

## `zitadel claim`

Claim this project to make it permanent. Opens a browser to create an account or sign in.

```
USAGE
  $ zitadel claim [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [--telemetry] [--no-open] [--no-wait |
    --challenge-id <value> | --timeout <value>]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --challenge-id=<value>  Wait for the link a --no-wait run printed, instead of creating a new one.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --no-open               Print the link instead of opening a browser.
      --no-wait               Print the link and exit, without opening a browser or waiting for the browser step. The
                              result names the command that waits for it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.
      --timeout=<value>       Seconds to wait for the browser step. Defaults to the link's own expiry (10 minutes).

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Claim this project to make it permanent. Opens a browser to create an account or sign in.

EXAMPLES
  $ zitadel claim

  $ zitadel claim --no-open

  $ zitadel claim --timeout 120

  $ zitadel claim --no-wait

  $ zitadel claim --challenge-id ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C
```

## `zitadel commands`

List all zitadel commands.

```
USAGE
  $ zitadel commands [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--telemetry]
    [--columns id|plugin|summary|type...] [--deprecated] [-x] [--hidden] [--no-truncate] [--sort id|plugin|summary|type]
    [--tree]

FLAGS
  -c, --cwd=<value>          Project directory to operate on.
  -n, --non-interactive      Disable prompts. Required when scripting or running as an agent.
  -v, --verbose              Verbose logging.
  -x, --extended             Show extra columns.
      --[no-]color           Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --columns=<option>...  Only show provided columns (comma-separated).
                             <options: id|plugin|summary|type>
      --debug                Debug logging.
      --deprecated           Show deprecated commands.
      --hidden               Show hidden commands.
      --input=<value>        The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                             positional arguments go under "args". Only the global flags may stand beside it.
      --no-truncate          Do not truncate output.
      --sort=<option>        [default: id] Property to sort by.
                             <options: id|plugin|summary|type>
      --[no-]telemetry       Send anonymous usage analytics. Disable with --no-telemetry.
      --tree                 Show tree of commands.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List all zitadel commands.
```

## `zitadel console`

Open the console of the server the project uses.

```
USAGE
  $ zitadel console [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [--telemetry] [--no-open]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --no-open          Print the link instead of opening a browser.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Open the console of the server the project uses.

  Where a local server was started, the console opens signed in as the local admin the start command created: run this
  in the directory it ran in, or one inside it, since the local admin is read from the nearest .zitadel/local/ on the
  way up. Otherwise a project on a cloud or self-hosted server opens that server's console, where you sign in yourself.

EXAMPLES
  $ zitadel console

  $ zitadel console --no-open
```

## `zitadel deploy`

Apply your local configuration to Zitadel.

```
USAGE
  $ zitadel deploy [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [-f] [--telemetry] [-m <value>]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                 Deploy even when the release leaves existing users unable to sign in, without asking.
                              Required for that when non-interactive.
  -m, --message=<value>       A short summary of what this release changes. Defaults to the pull request's title or the
                              current commit's subject.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Apply your local configuration to Zitadel.

  Builds a release from .zitadel/ and deploys it to the project. Use --dry-run to preview what would change.

EXAMPLES
  $ zitadel deploy -m 'add phone_number to human-user'

  $ zitadel deploy --dry-run

  $ zitadel deploy -m 'move users to the new schema' --force
```

## `zitadel deployment create`

Deploy an existing release to the project's origins.

```
USAGE
  $ zitadel deployment create --release <value> [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v]
    [--debug] [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [--telemetry] [-m
    <value>]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -m, --message=<value>       A short summary of why this deploys.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --release=<value>       (required) The release id to deploy.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Deploy an existing release to the project's origins.

EXAMPLES
  $ zitadel deployment create --release rel_01KX3RG8A7F0N9WD3P2E4YM5C1
```

## `zitadel deployment get DEPLOYMENT_ID`

Read one deployment by id.

```
USAGE
  $ zitadel deployment get DEPLOYMENT_ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  DEPLOYMENT_ID  The deployment to read.

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Read one deployment by id.

EXAMPLES
  $ zitadel deployment get dep_01KX5N7C9D2E7F0N9WD3P2E4YM6
```

## `zitadel deployment list`

List the project's deployments, newest first.

```
USAGE
  $ zitadel deployment list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--origin <value>] [--live] [--limit <value>]
    [-a | --page-token <value>] [--fields <value>] [--plain]

FLAGS
  -a, --all                   Fetch every page instead of one.
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>         Page size (server default 20, max 100).
      --live                  What each target serves now, not the full history.
      --origin=<value>        Only deployments that targeted this origin.
      --page-token=<value>    Continue from a previous page's next_page_token.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List the project's deployments, newest first.

EXAMPLES
  $ zitadel deployment list

  $ zitadel deployment list --all

  $ zitadel deployment list --live

  $ zitadel deployment list --origin https://app.acme.com
```

## `zitadel deployment rollback [DEPLOYMENT_ID]`

Roll back to an earlier deployment.

```
USAGE
  $ zitadel deployment rollback [DEPLOYMENT_ID] [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [-f] [--telemetry] [-m <value>]

ARGUMENTS
  [DEPLOYMENT_ID]  The deployment to roll back to. Omit to undo the last deploy.

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                 Roll back to the deployment without the confirmation prompt. Required when
                              non-interactive.
  -m, --message=<value>       A short summary of why this rolls back.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Roll back to an earlier deployment.

EXAMPLES
  $ zitadel deployment rollback

  $ zitadel deployment rollback dep_01KX5N7C9D2E7F0N9WD3P2E4YM6

  $ zitadel deployment rollback --force
```

## `zitadel doctor`

Verify local runtime and project state.

```
USAGE
  $ zitadel doctor [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [-f --fix] [--telemetry] [--image <value>] [--port <value>] [--runtime binary|docker] [-e <value>]
    [--env-file <value>]

FLAGS
  -c, --cwd=<value>       Project directory to operate on.
  -e, --env=<value>       Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                          platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force             With --fix, make repairs that replace an origin without the confirmation prompt. Required when
                          non-interactive.
  -n, --non-interactive   Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>    Override the resolved server URL.
  -v, --verbose           Verbose logging.
      --[no-]color        Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug             Debug logging.
      --dry-run           Preview without mutating files or the platform.
      --env-file=<value>  Read ZITADEL_* values from this file ahead of the process environment. A relative path is read
                          from the current directory, not from --cwd. Cannot be combined with --env.
      --fix               Repair missing files and stale managed wiring.
      --image=<value>     Container image to check.
      --input=<value>     The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                          positional arguments go under "args". Only the global flags may stand beside it.
      --port=<value>      Local HTTP port to check. Defaults to the port this directory's server uses.
      --runtime=<option>  Local runtime backend.
                          <options: binary|docker>
      --[no-]telemetry    Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Verify local runtime and project state.

EXAMPLES
  $ zitadel doctor

  $ zitadel doctor --fix
```

## `zitadel eject`

Remove managed files and local Zitadel state.

```
USAGE
  $ zitadel eject [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--dry-run] [-f]
    [--telemetry]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -f, --force            Remove the managed files and local state without the confirmation prompt. Required when
                         non-interactive.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Remove managed files and local Zitadel state.

ALIASES
  $ zitadel uninstall

EXAMPLES
  $ zitadel eject

  $ zitadel eject --dry-run

  $ zitadel eject --force
```

## `zitadel env`

Show which server and project resolve, and where each value came from.

```
USAGE
  $ zitadel env [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Show which server and project resolve, and where each value came from.

EXAMPLES
  $ zitadel env

  $ zitadel env --env production

  $ zitadel env --env-file ./infra/acme-staging.env
```

## `zitadel env add NAME`

Bind an environment to a project, creating the project if needed.

```
USAGE
  $ zitadel env add NAME [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [--telemetry] [--project <value>] [--app-url <value>] [--residency <value>] [--force]

ARGUMENTS
  NAME  The environment name, e.g. production.

FLAGS
  -c, --cwd=<value>        Project directory to operate on.
  -n, --non-interactive    Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>     Override the resolved server URL.
  -v, --verbose            Verbose logging.
      --app-url=<value>    The URL this environment's app is served from. It becomes ZITADEL_ISSUER and is registered
                           with a new project.
      --[no-]color         Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug              Debug logging.
      --dry-run            Preview without mutating files or the platform.
      --force              Overwrite an existing .env.<name>.local.
      --input=<value>      The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                           positional arguments go under "args". Only the global flags may stand beside it.
      --project=<value>    Bind this existing project instead of creating one. Its secrets come from
                           ZITADEL_PROJECT_SECRET and ZITADEL_PUBLISHABLE_KEY in the process environment.
      --residency=<value>  Where a new project's data is kept, such as eu or us. Zitadel Cloud needs one and asks in a
                           terminal; a self-hosted or local server takes none. It cannot be changed later.
      --[no-]telemetry     Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Bind an environment to a project, creating the project if needed.

EXAMPLES
  $ zitadel env add production --server https://preview.zitadel.com --app-url https://app.acme.com

  $ zitadel env add staging --server https://preview.zitadel.com --project proj_01K9AA9M3K7E2QX8VB4T
```

## `zitadel env list`

List the environments bound in this directory's .env files.

```
USAGE
  $ zitadel env list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>] [--plain]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List the environments bound in this directory's .env files.

EXAMPLES
  $ zitadel env list

  $ zitadel env list --plain
```

## `zitadel event get ID`

Get one event by id.

```
USAGE
  $ zitadel event get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  ID  event id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one event by id.

EXAMPLES
  $ zitadel event get <id>

  $ zitadel event get <id> --json
```

## `zitadel event list`

List events.

```
USAGE
  $ zitadel event list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--limit <value>] [-a | --page-token <value>]
    [--fields <value>] [--filter <value>...] [--sort <value>] [--plain]

FLAGS
  -a, --all
      Fetch every page instead of one.

  -c, --cwd=<value>
      Project directory to operate on.

  -e, --env=<value>
      Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting platform's build (VERCEL_ENV,
      or Netlify's CONTEXT), then development.

  -n, --non-interactive
      Disable prompts. Required when scripting or running as an agent.

  -s, --server=<value>
      Override the resolved server URL.

  -v, --verbose
      Verbose logging.

  --[no-]color
      Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.

  --debug
      Debug logging.

  --env-file=<value>
      Read ZITADEL_* values from this file ahead of the process environment. A relative path is read from the current
      directory, not from --cwd. Cannot be combined with --env.

  --fields=<value>
      Fields to show and to return under --json, comma-separated dot-paths (e.g. id,attributes.email). Defaults to the
      command's own columns.

  --filter=<value>...
      Filter as field=operation:value (operation defaults to equals). Fields: category (equals; values
      request|auth|session|admin|entity|signal|policy; repeats widen), event_type (equals; repeats widen), actor_id
      (equals), user_id (equals), session_id (equals), flow_id (equals), correlation_id (equals), request_id (equals),
      entity_type (equals), entity_id (equals), team_id (equals), operation_id (equals; repeats widen), status_class
      (equals; values 1xx|2xx|3xx|4xx|5xx; repeats widen), created_at (greater_than_or_equal|less_than).

  --input=<value>
      The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names; positional arguments go
      under "args". Only the global flags may stand beside it.

  --limit=<value>
      Page size (server default 20, max 100).

  --page-token=<value>
      Continue from a previous page's next_page_token.

  --plain
      Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.

  --project=<project-id>
      Act on this project instead of the one the folder is linked to. The folder's project secret is sent only to its own
      project; any other is acted on as you, with your sign-in or with ZITADEL_TOKEN.

  --sort=<value>
      Sort as field:direction (asc|desc). Fields: occurred_at.

  --[no-]telemetry
      Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List events.

EXAMPLES
  $ zitadel event list --json

  $ zitadel event list --all --json

  $ zitadel event list --filter category=equals:<value> --sort occurred_at:desc
```

## `zitadel flow-definition get FLOW`

Get one flow definition by flow name (newest revision) or revision id.

```
USAGE
  $ zitadel flow-definition get FLOW [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [-e <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  FLOW  flow name (newest revision) or revision id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one flow definition by flow name (newest revision) or revision id.

EXAMPLES
  $ zitadel flow-definition get <flow>

  $ zitadel flow-definition get <flow> --json
```

## `zitadel flow-definition list`

List flow definitions.

```
USAGE
  $ zitadel flow-definition list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--limit <value>] [-a | --page-token <value>]
    [--fields <value>] [--filter <value>...] [--plain]

FLAGS
  -a, --all                   Fetch every page instead of one.
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --filter=<value>...     Filter as field=operation:value (operation defaults to equals). Fields: name (equals),
                              purpose (equals), revisions (equals; values all|latest).
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>         Page size (server default 20, max 100).
      --page-token=<value>    Continue from a previous page's next_page_token.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List flow definitions.

EXAMPLES
  $ zitadel flow-definition list --json

  $ zitadel flow-definition list --all --json

  $ zitadel flow-definition list --filter name=equals:<value>
```

## `zitadel help`

Display help for zitadel.

```
USAGE
  $ zitadel help [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--telemetry]
    [--nested-commands]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --nested-commands  Include all nested commands in the output.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Display help for zitadel.
```

## `zitadel idp create`

Create an identity provider connection.

```
USAGE
  $ zitadel idp create [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--dry-run] [--project <project-id>] [--telemetry] [--slug <value>] [--protocol oidc]
    [--template <value>] [--display-name <value>] [--subject-claim <value>] [--claim-mapping <value>...]
    [--verified-claims <value>...] [--provisioning-creation disabled|auto] [--oidc-issuer <value>] [--oidc-jwks-uri
    <value>] [--oidc-id-token-mapping] [--oidc-authorization-endpoint <value>] [--oidc-token-endpoint <value>]
    [--oidc-userinfo-endpoint <value>] [--oidc-client-id <value>] [--oidc-client-secret <value>]
    [--oidc-token-endpoint-auth-method client_secret_basic|client_secret_post] [--oidc-scopes <value>...]
    [--oidc-pkce-enabled] [--oidc-static-authorize-parameters <value>...] [--data <value> | --file <value>] [--set
    <value>...]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

OPTIONAL FIELD FLAGS
  --claim-mapping=<value>...    Repeatable claim_mapping entry: key=value for a string, key:=value for JSON. Maps user
                                schema property names (keys) to provider claim names (values).
  --subject-claim=<value>       The claim (a named piece of user data the provider returns) that carries the provider's
                                stable subject…
  --template=<value>            A hint for rendering the provider (logo, colors).
  --verified-claims=<value>...  Repeatable verified_claims entry: key=value for a string, key:=value for JSON. Maps a
                                verifiable user schema property to its verification source: a claim name (read the
                                claim) or the…

RAW BODY FLAGS
  --data=<value>    Whole body as a JSON object. Field flags and --set apply over it.
  --file=<value>    Read the body from a JSON file; `-` reads stdin. Field flags and --set apply over it.
  --set=<value>...  Set one field by its dot path: path=value, or path:=json for JSON. Repeatable; applied after the
                    field flags, in order. A key that contains a dot is set through its parent: --set
                    'parent:={"a.b":"x"}'.

REQUIRED FIELD FLAGS
  --display-name=<value>  (required) Shown to the user on the sign-in button.
  --protocol=<option>     (required) The protocol used by the identity provider.
                          <options: oidc>
  --slug=<value>          (required) Stable identifier of the identity provider.

GLOBAL FLAGS
  --json  Format output as json.

OIDC FIELD FLAGS
  --oidc-authorization-endpoint=<value>          For a provider that exposes no .well-known document.
  --oidc-client-id=<value>                       (required with oidc.*) Either a literal, when all environments use the
                                                 same client, or a `${{ NAME }}` reference to a variable, when…
  --oidc-client-secret=<value>                   (required with oidc.*) A reference to the variable holding the client
                                                 secret, never the secret itself.
  --[no-]oidc-id-token-mapping                   Read user claims from the id_token instead of the userinfo endpoint,
                                                 for providers that populate only the…
  --oidc-issuer=<value>                          (required with oidc.*) Discovery base.
  --oidc-jwks-uri=<value>                        JWKS endpoint, for a provider that exposes no .well-known document.
  --[no-]oidc-pkce-enabled                       Send PKCE (`code_challenge` and `code_verifier`), which binds the code
                                                 exchange to the client that started it.
  --oidc-scopes=<value>...                       Repeatable, one value each. Must contain `openid`: without it the
                                                 provider returns no id_token and the sign-in is not OIDC.
  --oidc-static-authorize-parameters=<value>...  Repeatable oidc.static_authorize_parameters entry: key=value for a
                                                 string, key:=value for JSON. Extra provider-specific authorize
                                                 parameters (for example `prompt`).
  --oidc-token-endpoint=<value>                  For a provider that exposes no .well-known document.
  --oidc-token-endpoint-auth-method=<option>     How the client authenticates at the token endpoint.
                                                 <options: client_secret_basic|client_secret_post>
  --oidc-userinfo-endpoint=<value>               For a provider that exposes no .well-known document.

PROVISIONING FIELD FLAGS
  --provisioning-creation=<option>  <options: disabled|auto>

DESCRIPTION
  Create an identity provider connection.

EXAMPLES
  $ zitadel idp create --slug acme-sso --protocol oidc --display-name 'Acme SSO' --oidc-issuer https://sso.acme.example --oidc-client-id <client_id> --oidc-client-secret '${{ ACME_SSO_CLIENT_SECRET }}' --oidc-scopes openid --oidc-scopes profile --oidc-scopes email --json

  $ zitadel idp create --data '{...}' --json

  $ zitadel idp create --file ./identity-provider-connection.json
```

## `zitadel idp get ID`

Get one identity provider connection by id.

```
USAGE
  $ zitadel idp get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  ID  identity provider connection id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one identity provider connection by id.

EXAMPLES
  $ zitadel idp get <id>

  $ zitadel idp get <id> --json
```

## `zitadel idp list`

List identity provider connections.

```
USAGE
  $ zitadel idp list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--limit <value>] [-a | --page-token <value>]
    [--fields <value>] [--filter <value>...] [--sort <value>] [--plain]

FLAGS
  -a, --all                   Fetch every page instead of one.
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --filter=<value>...     Filter as field=operation:value (operation defaults to equals). Fields: slug
                              (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater
                              _than_or_equal), created_at (equals|not_equals|contains|not_contains|less_than|less_than_o
                              r_equal|greater_than|greater_than_or_equal).
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>         Page size (server default 20, max 100).
      --page-token=<value>    Continue from a previous page's next_page_token.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --sort=<value>          Sort as field:direction (asc|desc). Fields: slug, created_at.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List identity provider connections.

EXAMPLES
  $ zitadel idp list --json

  $ zitadel idp list --all --json

  $ zitadel idp list --filter slug=equals:<value> --sort slug:desc
```

## `zitadel invitation cancel [INVITATION_ID]`

Cancel a pending invitation so its link stops working, or remove an expired or declined one.

```
USAGE
  $ zitadel invitation cancel [INVITATION_ID] [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [-f] [--telemetry]

ARGUMENTS
  [INVITATION_ID]  The invitation to cancel. Omit it to pick a pending, expired or declined one.

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                 Cancel the invitation without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Cancel a pending invitation so its link stops working, or remove an expired or declined one.

EXAMPLES
  $ zitadel invitation cancel

  $ zitadel invitation cancel inv_01JCQK5R7T9V1X3Z5B7D9F1H3J

  $ zitadel invitation cancel inv_01JCQK5R7T9V1X3Z5B7D9F1H3J --force
```

## `zitadel invitation create`

Invite someone into the project with a link to share.

```
USAGE
  $ zitadel invitation create [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [--telemetry] [--name <value>] [--role
    viewer|editor|admin] [--replaces <value>]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --name=<value>          Who the invitation is for, shown to other administrators. Never matched.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --replaces=<value>      The invitation this one replaces; the new one keeps its journey.
      --role=<option>         The project role whoever accepts receives.
                              <options: viewer|editor|admin>
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Invite someone into the project with a link to share.

EXAMPLES
  $ zitadel invitation create

  $ zitadel invitation create --name "John Doe" --role editor

  $ zitadel invitation create --replaces inv_01JCQK5R7T9V1X3Z5B7D9F1H3J --role editor
```

## `zitadel invitation get INVITATION_ID`

Read one invitation by id.

```
USAGE
  $ zitadel invitation get INVITATION_ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  INVITATION_ID  The invitation to read.

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Read one invitation by id.

EXAMPLES
  $ zitadel invitation get inv_01JCQK5R7T9V1X3Z5B7D9F1H3J
```

## `zitadel invitation list`

List the project's invitations, newest first.

```
USAGE
  $ zitadel invitation list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--status pending|accepted|rejected|expired...]
    [--type project_member|team_member] [--limit <value>] [-a | --page-token <value>] [--fields <value>] [--plain]

FLAGS
  -a, --all                   Fetch every page instead of one.
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>         Page size (server default 20, max 100).
      --page-token=<value>    Continue from a previous page's next_page_token.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --status=<option>...    Only invitations with this status; repeat it for several. Without it, every status but
                              accepted.
                              <options: pending|accepted|rejected|expired>
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.
      --type=<option>         Only invitations of this type.
                              <options: project_member|team_member>

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List the project's invitations, newest first.

EXAMPLES
  $ zitadel invitation list

  $ zitadel invitation list --status pending

  $ zitadel invitation list --status accepted --status pending

  $ zitadel invitation list --all --json
```

## `zitadel login`

Sign in to a Zitadel server as yourself, in the browser.

```
USAGE
  $ zitadel login [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [--telemetry] [--no-open] [--timeout <value>]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --no-open          Print the sign-in link instead of opening a browser.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.
      --timeout=<value>  Seconds to wait for the browser. Defaults to 300.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Sign in to a Zitadel server as yourself, in the browser.

  The browser signs you in through the server's own login and asks which scopes to grant. The sign-in is kept in the
  CLI's config directory, outside every project, and refreshed as it expires. The commands that act as you, such as
  personal-access-token create, use it.

EXAMPLES
  $ zitadel login

  $ zitadel login --server https://example.zitadel.cloud

  $ zitadel login --no-open
```

## `zitadel logout`

Forget your sign-in at a Zitadel server on this machine.

```
USAGE
  $ zitadel logout [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [--telemetry]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Forget your sign-in at a Zitadel server on this machine.

  Your personal access tokens keep working; revoke them with personal-access-token revoke.

EXAMPLES
  $ zitadel logout

  $ zitadel logout --server https://example.zitadel.cloud
```

## `zitadel logs`

Show local Zitadel server logs.

```
USAGE
  $ zitadel logs [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--telemetry] [--follow |
    --json] [--level debug|info|warn|error] [--tail <value>]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --follow           Keep printing lines as the server writes them.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --level=<option>   Show only lines at this level or above.
                         <options: debug|info|warn|error>
      --tail=<value>     [default: 200] Number of lines to show, counting only those --level shows.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Show local Zitadel server logs.

  On a terminal, warnings are yellow and errors red. Run it in the directory the start command ran in, or one inside it:
  the server is found from the nearest .zitadel/local/ on the way up.

EXAMPLES
  $ zitadel logs --follow

  $ zitadel logs --level warn
```

## `zitadel origin add PATTERN`

Add an origin pattern to the project.

```
USAGE
  $ zitadel origin add PATTERN --kind primary|preview [--json] [-c <value>] [-s <value>] [--input <value>] [-n]
    [-v] [--debug] [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [--telemetry]

ARGUMENTS
  PATTERN  The origin pattern to add.

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --kind=<option>         (required) What the pattern is for.
                              <options: primary|preview>
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Add an origin pattern to the project.

EXAMPLES
  $ zitadel origin add https://app.acme.com --kind primary

  $ zitadel origin add 'https://*-acme.vercel.app' --kind preview
```

## `zitadel origin list`

List the origin patterns on the project.

```
USAGE
  $ zitadel origin list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>] [--plain]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List the origin patterns on the project.

EXAMPLES
  $ zitadel origin list

  $ zitadel origin list --plain
```

## `zitadel origin rm PATTERN`

Remove an origin pattern from the project.

```
USAGE
  $ zitadel origin rm PATTERN [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [-f] [--telemetry]

ARGUMENTS
  PATTERN  The origin pattern to remove.

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                 Remove the pattern without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Remove an origin pattern from the project.

EXAMPLES
  $ zitadel origin rm https://app.acme.com

  $ zitadel origin rm https://app.acme.com --force
```

## `zitadel personal-access-token create`

Create a personal access token for a CI job or an agent, acting as you.

```
USAGE
  $ zitadel personal-access-token create [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [--telemetry] [--name <value>] [--scope <value>...] [--expires-in <value>]

FLAGS
  -c, --cwd=<value>         Project directory to operate on.
  -n, --non-interactive     Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>      Override the resolved server URL.
  -v, --verbose             Verbose logging.
      --[no-]color          Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug               Debug logging.
      --dry-run             Preview without mutating files or the platform.
      --expires-in=<value>  Days until the token stops working, 1 to 90. Defaults to 30.
      --input=<value>       The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                            positional arguments go under "args". Only the global flags may stand beside it.
      --name=<value>        A name that tells this token from your others.
      --scope=<value>...    A scope the token may be used with; repeat it for several. At most what your sign-in holds.
      --[no-]telemetry      Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Create a personal access token for a CI job or an agent, acting as you.

  The token carries the scopes you give it, never more than your sign-in holds, and expires after --expires-in days (at
  most 90). It is shown once. Send it as an Authorization: Bearer header to the API or the MCP endpoint.

EXAMPLES
  $ zitadel personal-access-token create --name "Deploy from CI" --scope deployment.read --scope release.read

  $ zitadel personal-access-token create --name "Nightly report" --scope project.read --expires-in 7 --json
```

## `zitadel personal-access-token list`

List your personal access tokens, newest first. A token is never shown again.

```
USAGE
  $ zitadel personal-access-token list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--telemetry] [--limit <value>] [-a | --page-token <value>] [--fields <value>] [--plain]

FLAGS
  -a, --all                 Fetch every page instead of one.
  -c, --cwd=<value>         Project directory to operate on.
  -n, --non-interactive     Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>      Override the resolved server URL.
  -v, --verbose             Verbose logging.
      --[no-]color          Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug               Debug logging.
      --fields=<value>      Fields to show and to return under --json, comma-separated dot-paths (e.g.
                            id,attributes.email). Defaults to the command's own columns.
      --input=<value>       The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                            positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>       Page size (server default 20, max 100).
      --page-token=<value>  Continue from a previous page's next_page_token.
      --plain               Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --[no-]telemetry      Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List your personal access tokens, newest first. A token is never shown again.

EXAMPLES
  $ zitadel personal-access-token list

  $ zitadel personal-access-token list --all --json
```

## `zitadel personal-access-token revoke [TOKEN_ID]`

Revoke one of your personal access tokens, so it stops working at once.

```
USAGE
  $ zitadel personal-access-token revoke [TOKEN_ID] [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [--dry-run] [-f] [--telemetry]

ARGUMENTS
  [TOKEN_ID]  The token to revoke, tkn_…. Omit it to pick one of yours.

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -f, --force            Revoke the token without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Revoke one of your personal access tokens, so it stops working at once.

EXAMPLES
  $ zitadel personal-access-token revoke

  $ zitadel personal-access-token revoke tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E --force
```

## `zitadel platform session get ID`

Get one platform session by id.

```
USAGE
  $ zitadel platform session get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--telemetry] [--fields <value>]

ARGUMENTS
  ID  platform session id

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --fields=<value>   Fields to show and to return under --json, comma-separated dot-paths (e.g.
                         id,attributes.email). Defaults to the command's own columns.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one platform session by id.

EXAMPLES
  $ zitadel platform session get <id>

  $ zitadel platform session get <id> --json
```

## `zitadel platform session list`

List platform sessions.

```
USAGE
  $ zitadel platform session list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--telemetry] [--limit <value>] [-a | --page-token <value>] [--fields <value>] [--filter <value>...] [--sort
    <value>] [--plain]

FLAGS
  -a, --all
      Fetch every page instead of one.

  -c, --cwd=<value>
      Project directory to operate on.

  -n, --non-interactive
      Disable prompts. Required when scripting or running as an agent.

  -s, --server=<value>
      Override the resolved server URL.

  -v, --verbose
      Verbose logging.

  --[no-]color
      Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.

  --debug
      Debug logging.

  --fields=<value>
      Fields to show and to return under --json, comma-separated dot-paths (e.g. id,attributes.email). Defaults to the
      command's own columns.

  --filter=<value>...
      Filter as field=operation:value (operation defaults to equals). Fields: created_at
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal), user_id
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal), state
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal),
      lifecycle_owner_team_id
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal).

  --input=<value>
      The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names; positional arguments go
      under "args". Only the global flags may stand beside it.

  --limit=<value>
      Page size (server default 20, max 100).

  --page-token=<value>
      Continue from a previous page's next_page_token.

  --plain
      Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.

  --sort=<value>
      Sort as field:direction (asc|desc). Fields: created_at, user_id.

  --[no-]telemetry
      Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List platform sessions.

EXAMPLES
  $ zitadel platform session list --json

  $ zitadel platform session list --all --json

  $ zitadel platform session list --filter created_at=equals:<value> --sort created_at:desc
```

## `zitadel platform session revoke ID`

Revoke a platform session by id.

```
USAGE
  $ zitadel platform session revoke ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [-f] [--telemetry]

ARGUMENTS
  ID  platform session id

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -f, --force            Revoke the platform session without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Revoke a platform session by id.

EXAMPLES
  $ zitadel platform session revoke <id> --force --json
```

## `zitadel platform team create`

Create a platform team.

```
USAGE
  $ zitadel platform team create [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [--telemetry] [--name <value>] [--data <value> | --file <value>] [--set <value>...]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

RAW BODY FLAGS
  --data=<value>    Whole body as a JSON object. Field flags and --set apply over it.
  --file=<value>    Read the body from a JSON file; `-` reads stdin. Field flags and --set apply over it.
  --set=<value>...  Set one field by its dot path: path=value, or path:=json for JSON. Repeatable; applied after the
                    field flags, in order. A key that contains a dot is set through its parent: --set
                    'parent:={"a.b":"x"}'.

GLOBAL FLAGS
  --json  Format output as json.

REQUIRED FIELD FLAGS
  --name=<value>  (required) The name of the team.

DESCRIPTION
  Create a platform team.

EXAMPLES
  $ zitadel platform team create --name <name> --json

  $ zitadel platform team create --data '{...}' --json

  $ zitadel platform team create --file ./platform-team.json
```

## `zitadel platform team deactivate ID`

Deactivate a platform team by id.

```
USAGE
  $ zitadel platform team deactivate ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [-f] [--telemetry]

ARGUMENTS
  ID  platform team id

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -f, --force            Deactivate the platform team without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Deactivate a platform team by id.

EXAMPLES
  $ zitadel platform team deactivate <id> --force --json
```

## `zitadel platform team get ID`

Get one platform team by id.

```
USAGE
  $ zitadel platform team get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--telemetry] [--fields <value>]

ARGUMENTS
  ID  platform team id

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --fields=<value>   Fields to show and to return under --json, comma-separated dot-paths (e.g.
                         id,attributes.email). Defaults to the command's own columns.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one platform team by id.

EXAMPLES
  $ zitadel platform team get <id>

  $ zitadel platform team get <id> --json
```

## `zitadel platform team list`

List platform teams.

```
USAGE
  $ zitadel platform team list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--telemetry] [--limit <value>] [-a | --page-token <value>] [--fields <value>] [--filter <value>...] [--sort
    <value>] [--plain]

FLAGS
  -a, --all                 Fetch every page instead of one.
  -c, --cwd=<value>         Project directory to operate on.
  -n, --non-interactive     Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>      Override the resolved server URL.
  -v, --verbose             Verbose logging.
      --[no-]color          Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug               Debug logging.
      --fields=<value>      Fields to show and to return under --json, comma-separated dot-paths (e.g.
                            id,attributes.email). Defaults to the command's own columns.
      --filter=<value>...   Filter as field=operation:value (operation defaults to equals). Fields: created_at
                            (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_t
                            han_or_equal), name (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|gr
                            eater_than|greater_than_or_equal), status (equals|not_equals|contains|not_contains|less_than
                            |less_than_or_equal|greater_than|greater_than_or_equal).
      --input=<value>       The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                            positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>       Page size (server default 20, max 100).
      --page-token=<value>  Continue from a previous page's next_page_token.
      --plain               Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --sort=<value>        Sort as field:direction (asc|desc). Fields: created_at, name, status.
      --[no-]telemetry      Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List platform teams.

EXAMPLES
  $ zitadel platform team list --json

  $ zitadel platform team list --all --json

  $ zitadel platform team list --filter created_at=equals:<value> --sort created_at:desc
```

## `zitadel platform team update ID`

Update a platform team by id.

```
USAGE
  $ zitadel platform team update ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [-f] [--telemetry] [--name <value>] [--data <value> | --file <value>] [--set <value>...]

ARGUMENTS
  ID  platform team id

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -f, --force            Remove the fields set to null without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

RAW BODY FLAGS
  --data=<value>    Whole body as a JSON object. Field flags and --set apply over it.
  --file=<value>    Read the body from a JSON file; `-` reads stdin. Field flags and --set apply over it.
  --set=<value>...  Set one field by its dot path: path=value, or path:=json for JSON. Repeatable; applied after the
                    field flags, in order. A key that contains a dot is set through its parent: --set
                    'parent:={"a.b":"x"}'.

GLOBAL FLAGS
  --json  Format output as json.

OPTIONAL FIELD FLAGS
  --name=<value>  The new name of the team.

DESCRIPTION
  Update a platform team by id.

EXAMPLES
  $ zitadel platform team update <id> --data '{...}' --json

  $ zitadel platform team update <id> --file ./platform-team.json
```

## `zitadel platform user create`

Create a platform user.

```
USAGE
  $ zitadel platform user create [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [--telemetry] [--schema <value>] [--attributes <value>...] [--data <value> | --file <value>] [--set
    <value>...]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

REQUIRED FIELD FLAGS
  --attributes=<value>...  (required) Repeatable attributes entry: key=value for a string, key:=value for JSON. The
                           user's schema-defined content.
  --schema=<value>         (required) The ID of the schema that defines the content of `attributes`: the `id` that
                           `publishSchema` (`POST…

RAW BODY FLAGS
  --data=<value>    Whole body as a JSON object. Field flags and --set apply over it.
  --file=<value>    Read the body from a JSON file; `-` reads stdin. Field flags and --set apply over it.
  --set=<value>...  Set one field by its dot path: path=value, or path:=json for JSON. Repeatable; applied after the
                    field flags, in order. A key that contains a dot is set through its parent: --set
                    'parent:={"a.b":"x"}'.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Create a platform user.

EXAMPLES
  $ zitadel platform user create --schema <schema> --attributes <key>=<value> --json

  $ zitadel platform user create --data '{...}' --json

  $ zitadel platform user create --file ./platform-user.json
```

## `zitadel platform user delete ID`

Delete a platform user by id.

```
USAGE
  $ zitadel platform user delete ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [-f] [--telemetry]

ARGUMENTS
  ID  platform user id

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -f, --force            Delete the platform user without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Delete a platform user by id.

EXAMPLES
  $ zitadel platform user delete <id> --force --json
```

## `zitadel platform user get ID`

Get one platform user by id.

```
USAGE
  $ zitadel platform user get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--telemetry] [--fields <value>]

ARGUMENTS
  ID  platform user id

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --fields=<value>   Fields to show and to return under --json, comma-separated dot-paths (e.g.
                         id,attributes.email). Defaults to the command's own columns.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one platform user by id.

EXAMPLES
  $ zitadel platform user get <id>

  $ zitadel platform user get <id> --json
```

## `zitadel platform user list`

List platform users.

```
USAGE
  $ zitadel platform user list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--telemetry] [--limit <value>] [-a | --page-token <value>] [--fields <value>] [--filter <value>...] [--sort
    <value>] [--plain]

FLAGS
  -a, --all
      Fetch every page instead of one.

  -c, --cwd=<value>
      Project directory to operate on.

  -n, --non-interactive
      Disable prompts. Required when scripting or running as an agent.

  -s, --server=<value>
      Override the resolved server URL.

  -v, --verbose
      Verbose logging.

  --[no-]color
      Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.

  --debug
      Debug logging.

  --fields=<value>
      Fields to show and to return under --json, comma-separated dot-paths (e.g. id,attributes.email). Defaults to the
      command's own columns.

  --filter=<value>...
      Filter as field=operation:value (operation defaults to equals). Fields: created_at
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal), id
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal),
      identifier (starts_with), schema
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal),
      schema_object_type (equals|not_equals|contains), status
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal), team_id
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal),
      lifecycle_owner_team_id
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal).

  --input=<value>
      The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names; positional arguments go
      under "args". Only the global flags may stand beside it.

  --limit=<value>
      Page size (server default 20, max 100).

  --page-token=<value>
      Continue from a previous page's next_page_token.

  --plain
      Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.

  --sort=<value>
      Sort as field:direction (asc|desc). Fields: created_at, id, schema, status, lifecycle_owner_team_id.

  --[no-]telemetry
      Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List platform users.

EXAMPLES
  $ zitadel platform user list --json

  $ zitadel platform user list --all --json

  $ zitadel platform user list --filter created_at=equals:<value> --sort created_at:desc
```

## `zitadel platform user update ID`

Update a platform user by id.

```
USAGE
  $ zitadel platform user update ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [-f] [--telemetry] [--schema <value>] [--attributes <value>...] [--data <value> | --file <value>] [--set
    <value>...]

ARGUMENTS
  ID  platform user id

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -f, --force            Remove the fields set to null without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

OPTIONAL FIELD FLAGS
  --attributes=<value>...  Repeatable attributes entry: key=value for a string, key:=value for JSON. The changed
                           attributes only.
  --schema=<value>         The ID of the schema the user follows after this patch: the `id` that `publishSchema` (`POST…

RAW BODY FLAGS
  --data=<value>    Whole body as a JSON object. Field flags and --set apply over it.
  --file=<value>    Read the body from a JSON file; `-` reads stdin. Field flags and --set apply over it.
  --set=<value>...  Set one field by its dot path: path=value, or path:=json for JSON. Repeatable; applied after the
                    field flags, in order. A key that contains a dot is set through its parent: --set
                    'parent:={"a.b":"x"}'.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Update a platform user by id.

EXAMPLES
  $ zitadel platform user update <id> --data '{...}' --json

  $ zitadel platform user update <id> --file ./platform-user.json
```

## `zitadel policy get POLICY`

Get one policy by policy id or name.

```
USAGE
  $ zitadel policy get POLICY [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [-e <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  POLICY  policy id or name

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one policy by policy id or name.

EXAMPLES
  $ zitadel policy get <policy>

  $ zitadel policy get <policy> --json
```

## `zitadel policy list`

List policies.

```
USAGE
  $ zitadel policy list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--limit <value>] [-a | --page-token <value>]
    [--fields <value>] [--filter <value>...] [--plain]

FLAGS
  -a, --all                   Fetch every page instead of one.
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --filter=<value>...     Filter as field=operation:value (operation defaults to equals). Fields: policy (equals).
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>         Page size (server default 20, max 100).
      --page-token=<value>    Continue from a previous page's next_page_token.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List policies.

EXAMPLES
  $ zitadel policy list --json

  $ zitadel policy list --all --json

  $ zitadel policy list --filter policy=equals:<value>
```

## `zitadel policy test [POLICY]`

Run the test cases in .zitadel/policies/ against the policies.

```
USAGE
  $ zitadel policy test [POLICY] [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--release <value>]

ARGUMENTS
  [POLICY]  Test only this policy, such as password.

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --release=<value>       Test the policies a release pins (rel_…) instead of the files in .zitadel/policies/.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Run the test cases in .zitadel/policies/ against the policies.

  A policy's cases live beside it in <policy>.test.json, such as password.test.json: each case holds an input, such as a
  password, and the decision you expect. Inputs go in that file, not on the command line.
  https://preview.zitadel.com/docs/guides/test-policies walks through an example.

  The server evaluates every case, so the command needs a connection to it. By default the cases run against the policy
  files in .zitadel/policies/; --release runs them against the policies a release pins. Testing publishes nothing and
  leaves the live policies as they are.

EXAMPLES
  $ zitadel policy test

  $ zitadel policy test password

  $ zitadel policy test --release rel_01KXB7C2M4N7F0N9WD3P2E4YM7

  $ zitadel policy test --json
```

## `zitadel preview`

Deploy a release from .zitadel/ to a pull-request build's preview URLs.

```
USAGE
  $ zitadel preview [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--dry-run] [--telemetry] [--origin <value>...] [--ttl <value>] [-m <value>]
    [--strict]

FLAGS
  -c, --cwd=<value>        Project directory to operate on.
  -e, --env=<value>        Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                           platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -m, --message=<value>    A short summary of what this release changes. Defaults to the pull request's title or the
                           current commit's subject.
  -n, --non-interactive    Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>     Override the resolved server URL.
  -v, --verbose            Verbose logging.
      --[no-]color         Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug              Debug logging.
      --dry-run            Preview without mutating files or the platform.
      --env-file=<value>   Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                           read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>      The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                           positional arguments go under "args". Only the global flags may stand beside it.
      --origin=<value>...  A preview URL to deploy to, instead of detecting them from the platform build. Repeatable.
      --strict             Fail instead of warning when no preview credential (ZITADEL_PROJECT_SECRET) is set.
      --[no-]telemetry     Send anonymous usage analytics. Disable with --no-telemetry.
      --ttl=<value>        How long the preview stays live, such as 7d, 12h or 90m. Between 60s and 365d. Defaults to
                           the project's own lifetime.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Deploy a release from .zitadel/ to a pull-request build's preview URLs.

EXAMPLES
  $ zitadel preview

  $ zitadel preview --origin https://acme-git-sso-acmeinc.vercel.app

  $ zitadel preview --ttl 24h

  $ zitadel preview -m 'add phone_number to human-user'
```

## `zitadel preview list`

List the project's live previews, newest first.

```
USAGE
  $ zitadel preview list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--telemetry] [--limit <value>] [-a | --page-token <value>] [--fields <value>]
    [--plain]

FLAGS
  -a, --all                 Fetch every page instead of one.
  -c, --cwd=<value>         Project directory to operate on.
  -e, --env=<value>         Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                            platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive     Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>      Override the resolved server URL.
  -v, --verbose             Verbose logging.
      --[no-]color          Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug               Debug logging.
      --env-file=<value>    Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                            read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>      Fields to show and to return under --json, comma-separated dot-paths (e.g.
                            id,attributes.email). Defaults to the command's own columns.
      --input=<value>       The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                            positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>       Page size (server default 20, max 100).
      --page-token=<value>  Continue from a previous page's next_page_token.
      --plain               Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --[no-]telemetry      Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List the project's live previews, newest first.

EXAMPLES
  $ zitadel preview list

  $ zitadel preview list --all

  $ zitadel preview list --plain
```

## `zitadel preview rm URL`

Remove a live preview from the project.

```
USAGE
  $ zitadel preview rm URL [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [-e <value>] [--env-file <value>] [--dry-run] [-f] [--telemetry]

ARGUMENTS
  URL  The preview URL to remove.

FLAGS
  -c, --cwd=<value>       Project directory to operate on.
  -e, --env=<value>       Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                          platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force             Remove the preview without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive   Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>    Override the resolved server URL.
  -v, --verbose           Verbose logging.
      --[no-]color        Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug             Debug logging.
      --dry-run           Preview without mutating files or the platform.
      --env-file=<value>  Read ZITADEL_* values from this file ahead of the process environment. A relative path is read
                          from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>     The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                          positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry    Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Remove a live preview from the project.

EXAMPLES
  $ zitadel preview rm https://acme-git-sso-acmeinc.vercel.app

  $ zitadel preview rm https://acme-git-sso-acmeinc.vercel.app --force
```

## `zitadel project get ID`

Get one project by id.

```
USAGE
  $ zitadel project get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--telemetry] [--fields <value>]

ARGUMENTS
  ID  project id

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --fields=<value>   Fields to show and to return under --json, comma-separated dot-paths (e.g.
                         id,attributes.email). Defaults to the command's own columns.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one project by id.

EXAMPLES
  $ zitadel project get <id>

  $ zitadel project get <id> --json
```

## `zitadel project list`

List projects.

```
USAGE
  $ zitadel project list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--telemetry] [--limit <value>] [-a | --page-token <value>] [--fields <value>] [--sort <value>] [--plain]

FLAGS
  -a, --all                 Fetch every page instead of one.
  -c, --cwd=<value>         Project directory to operate on.
  -n, --non-interactive     Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>      Override the resolved server URL.
  -v, --verbose             Verbose logging.
      --[no-]color          Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug               Debug logging.
      --fields=<value>      Fields to show and to return under --json, comma-separated dot-paths (e.g.
                            id,attributes.email). Defaults to the command's own columns.
      --input=<value>       The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                            positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>       Page size (server default 20, max 100).
      --page-token=<value>  Continue from a previous page's next_page_token.
      --plain               Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --sort=<value>        Sort as field:direction (asc|desc). Fields: created_at.
      --[no-]telemetry      Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List projects.

EXAMPLES
  $ zitadel project list --json

  $ zitadel project list --all --json
```

## `zitadel project update ID`

Update a project by id.

```
USAGE
  $ zitadel project update ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [-f] [--telemetry] [--name <value>] [--password-hash-algorithm
    argon2i|argon2id|bcrypt|scrypt|pbkdf2|sha2] [--password-hash-params-time <value>] [--password-hash-params-memory
    <value>] [--password-hash-params-threads <value>] [--password-hash-params-cost <value>]
    [--password-hash-params-rounds <value>] [--password-hash-params-hash sha1|sha224|sha256|sha384|sha512] [--data
    <value> | --file <value>] [--set <value>...]

ARGUMENTS
  ID  project id

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -f, --force            Remove the fields set to null without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

RAW BODY FLAGS
  --data=<value>    Whole body as a JSON object. Field flags and --set apply over it.
  --file=<value>    Read the body from a JSON file; `-` reads stdin. Field flags and --set apply over it.
  --set=<value>...  Set one field by its dot path: path=value, or path:=json for JSON. Repeatable; applied after the
                    field flags, in order. A key that contains a dot is set through its parent: --set
                    'parent:={"a.b":"x"}'.

GLOBAL FLAGS
  --json  Format output as json.

OPTIONAL FIELD FLAGS
  --name=<value>  The name of the project.

PASSWORD HASH FIELD FLAGS
  --password-hash-algorithm=<option>      (required with password_hash.*) The hashing algorithm.
                                          <options: argon2i|argon2id|bcrypt|scrypt|pbkdf2|sha2>
  --password-hash-params-cost=<value>     bcrypt cost, or scrypt's log2 of the CPU/memory cost.
  --password-hash-params-hash=<option>    The underlying hash.
                                          <options: sha1|sha224|sha256|sha384|sha512>
  --password-hash-params-memory=<value>   argon2 memory in KiB.
  --password-hash-params-rounds=<value>   pbkdf2 or sha2 iteration count.
  --password-hash-params-threads=<value>  argon2 lanes.
  --password-hash-params-time=<value>     argon2 passes over memory.

DESCRIPTION
  Update a project by id.

EXAMPLES
  $ zitadel project update <id> --data '{...}' --json

  $ zitadel project update <id> --file ./project.json
```

## `zitadel project use [PROJECT_ID]`

Choose the project commands act on outside a linked folder. --project and a folder linked to a project still win; an agent always names its project with --project.

```
USAGE
  $ zitadel project use [PROJECT_ID] [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [--dry-run] [--telemetry] [--unset]

ARGUMENTS
  [PROJECT_ID]  The project to use, proj_…. Omit it to pick one of yours.

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.
      --unset            Forget the project chosen, so only a folder or --project names one.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Choose the project commands act on outside a linked folder. --project and a folder linked to a project still win; an
  agent always names its project with --project.

EXAMPLES
  $ zitadel project use

  $ zitadel project use proj_01JD3B7K2M9P4R6T8V0X2Z4C6E

  $ zitadel project use --unset
```

## `zitadel pull [TARGET]`

Rebuild your .zitadel/ files from a release.

```
USAGE
  $ zitadel pull [TARGET] [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [--telemetry]

ARGUMENTS
  [TARGET]  [default: latest] What to pull: 'latest' (the live release), a release id (rel_…), or a deployment id
            (dep_…).

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Rebuild your .zitadel/ files from a release.

  Writes .zitadel/ from the revisions a released snapshot pins.

EXAMPLES
  $ zitadel pull

  $ zitadel pull rel_01KX3RG8A7F0N9WD3P2E4YM5C1

  $ zitadel pull dep_01KX5N7C9D2E7F0N9WD3P2E4YM6
```

## `zitadel release create`

Build a release from .zitadel/ without deploying it.

```
USAGE
  $ zitadel release create [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [--telemetry] [-m <value>]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -m, --message=<value>       A short summary of what this release changes.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Build a release from .zitadel/ without deploying it.

EXAMPLES
  $ zitadel release create

  $ zitadel release create -m 'add phone_number to human-user'
```

## `zitadel release get ID`

Get one release by id.

```
USAGE
  $ zitadel release get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  ID  release id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one release by id.

EXAMPLES
  $ zitadel release get <id>

  $ zitadel release get <id> --json
```

## `zitadel release list`

List releases.

```
USAGE
  $ zitadel release list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--limit <value>] [-a | --page-token <value>]
    [--fields <value>] [--plain]

FLAGS
  -a, --all                   Fetch every page instead of one.
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>         Page size (server default 20, max 100).
      --page-token=<value>    Continue from a previous page's next_page_token.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List releases.

EXAMPLES
  $ zitadel release list --json

  $ zitadel release list --all --json
```

## `zitadel release revoke RELEASE_ID`

Revoke a release so its content is never served again.

```
USAGE
  $ zitadel release revoke RELEASE_ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [-f] [--telemetry]

ARGUMENTS
  RELEASE_ID  The release to revoke.

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                 Revoke the release without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Revoke a release so its content is never served again.

EXAMPLES
  $ zitadel release revoke rel_01KX3RG8A7F0N9WD3P2E4YM5C1

  $ zitadel release revoke rel_01KX3RG8A7F0N9WD3P2E4YM5C1 --force
```

## `zitadel reset`

Delete the local Zitadel server runtime and data.

```
USAGE
  $ zitadel reset [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--dry-run] [-f]
    [--telemetry]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -f, --force            Delete the local runtime and its data without the confirmation prompt. Required when
                         non-interactive.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Delete the local Zitadel server runtime and data.

EXAMPLES
  $ zitadel reset

  $ zitadel reset --force
```

## `zitadel resources`

List the resources this CLI manages.

```
USAGE
  $ zitadel resources [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--telemetry] [--fields <value>] [--plain]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>   Override the resolved server URL.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --fields=<value>   Fields to show and to return under --json, comma-separated dot-paths (e.g.
                         id,attributes.email). Defaults to the command's own columns.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --plain            Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List the resources this CLI manages.

  Shows what can be done to each.

EXAMPLES
  $ zitadel resources

  $ zitadel resources --json

  $ zitadel resources --json | jq -r '.data.items[] | "\(.topic): \(.verbs | join(", "))"'
```

## `zitadel role-assignment create`

Create a role assignment.

```
USAGE
  $ zitadel role-assignment create [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--dry-run] [--project <project-id>] [--telemetry] [--role viewer|editor|admin]
    [--expires-at <value>] [--user-user-id <value>] [--user-identifier <value>] [--team-team-id <value>] [--team-name
    <value>] [--data <value> | --file <value>] [--set <value>...]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

RAW BODY FLAGS
  --data=<value>    Whole body as a JSON object. Field flags and --set apply over it.
  --file=<value>    Read the body from a JSON file; `-` reads stdin. Field flags and --set apply over it.
  --set=<value>...  Set one field by its dot path: path=value, or path:=json for JSON. Repeatable; applied after the
                    field flags, in order. A key that contains a dot is set through its parent: --set
                    'parent:={"a.b":"x"}'.

OPTIONAL FIELD FLAGS
  --expires-at=<value>  Optional expiry.

GLOBAL FLAGS
  --json  Format output as json.

REQUIRED FIELD FLAGS
  --role=<option>  (required) The role on the project (`object_type` `project`).
                   <options: viewer|editor|admin>

TEAM FIELD FLAGS
  --team-name=<value>     Team name, unique per project case-insensitively.
  --team-team-id=<value>

USER FIELD FLAGS
  --user-identifier=<value>  The user schema's designated identifier (`x-identifier`), looked up in the platform
                             project.
  --user-user-id=<value>

DESCRIPTION
  Create a role assignment.

EXAMPLES
  $ zitadel role-assignment create --role viewer --user-identifier alice@acme.com --json

  $ zitadel role-assignment create --data '{...}' --json

  $ zitadel role-assignment create --file ./role-assignment.json
```

## `zitadel role-assignment delete ID`

Delete a role assignment by id.

```
USAGE
  $ zitadel role-assignment delete ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--dry-run] [-f] [--project <project-id>] [--telemetry]

ARGUMENTS
  ID  role assignment id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                 Delete the role assignment without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Delete a role assignment by id.

EXAMPLES
  $ zitadel role-assignment delete <id> --force --json
```

## `zitadel role-assignment get ID`

Get one role assignment by id.

```
USAGE
  $ zitadel role-assignment get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  ID  role assignment id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one role assignment by id.

EXAMPLES
  $ zitadel role-assignment get <id>

  $ zitadel role-assignment get <id> --json
```

## `zitadel role-assignment list`

List role assignments.

```
USAGE
  $ zitadel role-assignment list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--limit <value>] [-a | --page-token <value>]
    [--fields <value>] [--filter <value>...] [--sort <value>] [--plain]

FLAGS
  -a, --all
      Fetch every page instead of one.

  -c, --cwd=<value>
      Project directory to operate on.

  -e, --env=<value>
      Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting platform's build (VERCEL_ENV,
      or Netlify's CONTEXT), then development.

  -n, --non-interactive
      Disable prompts. Required when scripting or running as an agent.

  -s, --server=<value>
      Override the resolved server URL.

  -v, --verbose
      Verbose logging.

  --[no-]color
      Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.

  --debug
      Debug logging.

  --env-file=<value>
      Read ZITADEL_* values from this file ahead of the process environment. A relative path is read from the current
      directory, not from --cwd. Cannot be combined with --env.

  --fields=<value>
      Fields to show and to return under --json, comma-separated dot-paths (e.g. id,attributes.email). Defaults to the
      command's own columns.

  --filter=<value>...
      Filter as field=operation:value (operation defaults to equals). Fields: created_at
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal), user_id
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal), team_id
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal), role
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal),
      expires_at
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal).

  --input=<value>
      The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names; positional arguments go
      under "args". Only the global flags may stand beside it.

  --limit=<value>
      Page size (server default 20, max 100).

  --page-token=<value>
      Continue from a previous page's next_page_token.

  --plain
      Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.

  --project=<project-id>
      Act on this project instead of the one the folder is linked to. The folder's project secret is sent only to its own
      project; any other is acted on as you, with your sign-in or with ZITADEL_TOKEN.

  --sort=<value>
      Sort as field:direction (asc|desc). Fields: created_at, expires_at, id.

  --[no-]telemetry
      Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List role assignments.

EXAMPLES
  $ zitadel role-assignment list --json

  $ zitadel role-assignment list --all --json

  $ zitadel role-assignment list --filter created_at=equals:<value> --sort created_at:desc
```

## `zitadel schema get SCHEMA`

Get one schema by object type (current revision) or revision id.

```
USAGE
  $ zitadel schema get SCHEMA [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [-e <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  SCHEMA  object type (current revision) or revision id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one schema by object type (current revision) or revision id.

EXAMPLES
  $ zitadel schema get <schema>

  $ zitadel schema get <schema> --json
```

## `zitadel schema list`

List schemas.

```
USAGE
  $ zitadel schema list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--limit <value>] [-a | --page-token <value>]
    [--fields <value>] [--filter <value>...] [--plain]

FLAGS
  -a, --all                   Fetch every page instead of one.
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --filter=<value>...     Filter as field=operation:value (operation defaults to equals). Fields: object_type
                              (equals), kind (equals), revisions (equals; values all|latest).
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>         Page size (server default 20, max 100).
      --page-token=<value>    Continue from a previous page's next_page_token.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List schemas.

EXAMPLES
  $ zitadel schema list --json

  $ zitadel schema list --all --json

  $ zitadel schema list --filter object_type=equals:<value>
```

## `zitadel search`

Search for a command.

```
USAGE
  $ zitadel search

DESCRIPTION
  Search for a command.

  Once you select a command, hit enter and it will show the help for that command.
```

_See code: [@oclif/plugin-search](https://github.com/oclif/plugin-search/blob/v1.3.0/src/commands/search.ts)_

## `zitadel session get ID`

Get one session by id.

```
USAGE
  $ zitadel session get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  ID  session id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one session by id.

EXAMPLES
  $ zitadel session get <id>

  $ zitadel session get <id> --json
```

## `zitadel session list`

List sessions.

```
USAGE
  $ zitadel session list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--limit <value>] [-a | --page-token <value>]
    [--fields <value>] [--filter <value>...] [--sort <value>] [--plain]

FLAGS
  -a, --all
      Fetch every page instead of one.

  -c, --cwd=<value>
      Project directory to operate on.

  -e, --env=<value>
      Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting platform's build (VERCEL_ENV,
      or Netlify's CONTEXT), then development.

  -n, --non-interactive
      Disable prompts. Required when scripting or running as an agent.

  -s, --server=<value>
      Override the resolved server URL.

  -v, --verbose
      Verbose logging.

  --[no-]color
      Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.

  --debug
      Debug logging.

  --env-file=<value>
      Read ZITADEL_* values from this file ahead of the process environment. A relative path is read from the current
      directory, not from --cwd. Cannot be combined with --env.

  --fields=<value>
      Fields to show and to return under --json, comma-separated dot-paths (e.g. id,attributes.email). Defaults to the
      command's own columns.

  --filter=<value>...
      Filter as field=operation:value (operation defaults to equals). Fields: created_at
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal), user_id
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal), state
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal),
      lifecycle_owner_team_id
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal).

  --input=<value>
      The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names; positional arguments go
      under "args". Only the global flags may stand beside it.

  --limit=<value>
      Page size (server default 20, max 100).

  --page-token=<value>
      Continue from a previous page's next_page_token.

  --plain
      Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.

  --project=<project-id>
      Act on this project instead of the one the folder is linked to. The folder's project secret is sent only to its own
      project; any other is acted on as you, with your sign-in or with ZITADEL_TOKEN.

  --sort=<value>
      Sort as field:direction (asc|desc). Fields: created_at, user_id.

  --[no-]telemetry
      Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List sessions.

EXAMPLES
  $ zitadel session list --json

  $ zitadel session list --all --json

  $ zitadel session list --filter created_at=equals:<value> --sort created_at:desc
```

## `zitadel session revoke ID`

Revoke a session by id.

```
USAGE
  $ zitadel session revoke ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--dry-run] [-f] [--project <project-id>] [--telemetry]

ARGUMENTS
  ID  session id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                 Revoke the session without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Revoke a session by id.

EXAMPLES
  $ zitadel session revoke <id> --force --json
```

## `zitadel settings oauth enable`

Turn the project's OAuth authorization server on: write the switch into .zitadel/oauth/.

```
USAGE
  $ zitadel settings oauth enable [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--dry-run]
    [--telemetry]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Turn the project's OAuth authorization server on: write the switch into .zitadel/oauth/.
```

## `zitadel setup`

Create a Zitadel project and scaffold local auth. An interactive setup ends with a note about the Zitadel agent skills, shown once per machine; set NO_SKILLS_PROMPT=1 to hide it.

```
USAGE
  $ zitadel setup [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [--dry-run] [-f] [--telemetry] [--framework
    next|nuxt|tanstack-start|react|vue|solid-start|solid|sveltekit|svelte|qwik-router|qwik|angular] [--renderer react]
    [--dev-port <value>] [--residency <value>] [--skip-install] [--git] [--preset password-first|passkey-first]
    [--use-case minimal|consumer|business] [--password-min-length <value>] [--sso google|custom] [--sso-client-id
    <value>] [--sso-slug <value>] [--sso-display-name <value>] [--sso-issuer <value>] [--sso-scopes <value>]

FLAGS
  -c, --cwd=<value>                  Project directory to operate on.
  -f, --force                        Overwrite managed files that already exist, scaffold into a non-empty directory,
                                     and remove the previous origin when --dev-port moves the app.
  -n, --non-interactive              Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>               Override the resolved server URL.
  -v, --verbose                      Verbose logging.
      --[no-]color                   Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are
                                     honored too.
      --debug                        Debug logging.
      --dev-port=<value>             Dev-server port; also the issuer origin registered with Zitadel. Defaults to the
                                     detected port. Use distinct ports to run several scaffolded apps side by side. In
                                     an app already set up, moves it to this port: the dev script, ZITADEL_ISSUER and
                                     the allowed origin.
      --dry-run                      Preview without mutating files or the platform.
      --framework=<option>           Framework to target.
                                     <options: next|nuxt|tanstack-start|react|vue|solid-start|solid|sveltekit|svelte|qwi
                                     k-router|qwik|angular>
      --[no-]git                     Commit the project setup writes, initialising a repository first when there is
                                     none, so a release records the commit it was built from. Refuses a repository that
                                     already has uncommitted work. Use --no-git to leave version control alone.
      --input=<value>                The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag
                                     names; positional arguments go under "args". Only the global flags may stand beside
                                     it.
      --password-min-length=<value>  Minimum password length for the project's password policy, for example 12; 0 sets
                                     none. Without it, setup sets 15, the NIST minimum for password-only sign-in; change
                                     it in .zitadel/policies/ later.
      --preset=<option>              Sign-in preset for the scaffolded schema and login flow (default: password-first).
                                     <options: password-first|passkey-first>
      --renderer=<option>            Renderer (default: react). Not yet available: web-component.
                                     <options: react>
      --residency=<value>            Where the project's data is kept, such as eu or us. Zitadel Cloud needs one and
                                     asks in a terminal; a self-hosted or local server takes none. It cannot be changed
                                     later.
      --skip-install                 Do not install dependencies after setup updates package.json.
      --sso=<option>                 Social sign-in provider to enable while scaffolding, e.g. google. Skips the
                                     wizard's provider question; needs --sso-client-id, and the OAuth application must
                                     already be registered with the provider. Pipe the client secret in on stdin; never
                                     pass it as a flag.
                                     <options: google|custom>
      --sso-client-id=<value>        Client id of the OAuth application registered with the --sso provider.
      --sso-display-name=<value>     With --sso custom: the name shown on the sign-in button.
      --sso-issuer=<value>           With --sso custom: the provider's issuer URL. Its endpoints come from OIDC
                                     discovery.
      --sso-scopes=<value>           With --sso custom: the scopes to request, separated by spaces or commas. Must
                                     include openid. Default: openid profile email.
      --sso-slug=<value>             With --sso custom: the name of the connection. Schemas and flows refer to it.
      --[no-]telemetry               Send anonymous usage analytics. Disable with --no-telemetry.
      --use-case=<option>            Use case for the scaffolded schema fields: who signs in to the app (default:
                                     minimal).
                                     <options: minimal|consumer|business>

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Create a Zitadel project and scaffold local auth. An interactive setup ends with a note about the Zitadel agent
  skills, shown once per machine; set NO_SKILLS_PROMPT=1 to hide it.

EXAMPLES
  $ zitadel setup --framework next

  $ zitadel setup --framework react --dev-port 3000
```

## `zitadel skills add`

Add the Zitadel agent skills to this project.

```
USAGE
  $ zitadel skills add [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--dry-run]
    [--telemetry]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Add the Zitadel agent skills to this project.

  Adds the skills of this CLI's version to .agents/skills, which most coding agents read, and to .claude/skills for
  Claude Code. Run it again after updating the CLI to replace them with the new version's.

EXAMPLES
  $ zitadel skills add

  $ zitadel skills add --cwd my-app
```

## `zitadel start`

Start a local Zitadel server.

```
USAGE
  $ zitadel start [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--dry-run]
    [--telemetry] [--image <value>] [--port <value>] [--runtime binary|docker]

FLAGS
  -c, --cwd=<value>       Project directory to operate on.
  -n, --non-interactive   Disable prompts. Required when scripting or running as an agent.
  -v, --verbose           Verbose logging.
      --[no-]color        Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug             Debug logging.
      --dry-run           Preview without mutating files or the platform.
      --image=<value>     Container image to run.
      --input=<value>     The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                          positional arguments go under "args". Only the global flags may stand beside it.
      --port=<value>      Local HTTP port. By default this directory keeps the port it had, or takes the first free one
                          from 8080.
      --runtime=<option>  Local runtime backend.
                          <options: binary|docker>
      --[no-]telemetry    Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Start a local Zitadel server.

EXAMPLES
  $ zitadel start

  $ zitadel start --port 8080

  $ zitadel start --runtime docker
```

## `zitadel status`

Summarize the local Zitadel server and project state.

```
USAGE
  $ zitadel status [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Summarize the local Zitadel server and project state.

EXAMPLES
  $ zitadel status

  $ zitadel status --json
```

## `zitadel stop`

Stop the local Zitadel server.

```
USAGE
  $ zitadel stop [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--dry-run]
    [--telemetry] [--all]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --all              Stop all discovered CLI-managed local Zitadel runtime processes.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Stop the local Zitadel server.

EXAMPLES
  $ zitadel stop

  $ zitadel stop --all
```

## `zitadel team create`

Create a team.

```
USAGE
  $ zitadel team create [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--dry-run] [--project <project-id>] [--telemetry] [--name <value>] [--data <value> |
    --file <value>] [--set <value>...]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

RAW BODY FLAGS
  --data=<value>    Whole body as a JSON object. Field flags and --set apply over it.
  --file=<value>    Read the body from a JSON file; `-` reads stdin. Field flags and --set apply over it.
  --set=<value>...  Set one field by its dot path: path=value, or path:=json for JSON. Repeatable; applied after the
                    field flags, in order. A key that contains a dot is set through its parent: --set
                    'parent:={"a.b":"x"}'.

GLOBAL FLAGS
  --json  Format output as json.

REQUIRED FIELD FLAGS
  --name=<value>  (required) The name of the team.

DESCRIPTION
  Create a team.

EXAMPLES
  $ zitadel team create --name <name> --json

  $ zitadel team create --data '{...}' --json

  $ zitadel team create --file ./team.json
```

## `zitadel team deactivate ID`

Deactivate a team by id.

```
USAGE
  $ zitadel team deactivate ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--dry-run] [-f] [--project <project-id>] [--telemetry]

ARGUMENTS
  ID  team id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                 Deactivate the team without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Deactivate a team by id.

EXAMPLES
  $ zitadel team deactivate <id> --force --json
```

## `zitadel team get ID`

Get one team by id.

```
USAGE
  $ zitadel team get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  ID  team id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one team by id.

EXAMPLES
  $ zitadel team get <id>

  $ zitadel team get <id> --json
```

## `zitadel team list`

List teams.

```
USAGE
  $ zitadel team list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--limit <value>] [-a | --page-token <value>]
    [--fields <value>] [--filter <value>...] [--sort <value>] [--plain]

FLAGS
  -a, --all                   Fetch every page instead of one.
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --filter=<value>...     Filter as field=operation:value (operation defaults to equals). Fields: created_at
                              (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater
                              _than_or_equal), name (equals|not_equals|contains|not_contains|less_than|less_than_or_equa
                              l|greater_than|greater_than_or_equal), status (equals|not_equals|contains|not_contains|les
                              s_than|less_than_or_equal|greater_than|greater_than_or_equal).
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --limit=<value>         Page size (server default 20, max 100).
      --page-token=<value>    Continue from a previous page's next_page_token.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --sort=<value>          Sort as field:direction (asc|desc). Fields: created_at, name, status.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List teams.

EXAMPLES
  $ zitadel team list --json

  $ zitadel team list --all --json

  $ zitadel team list --filter created_at=equals:<value> --sort created_at:desc
```

## `zitadel team update ID`

Update a team by id.

```
USAGE
  $ zitadel team update ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--dry-run] [-f] [--project <project-id>] [--telemetry] [--name <value>] [--data
    <value> | --file <value>] [--set <value>...]

ARGUMENTS
  ID  team id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                 Remove the fields set to null without the confirmation prompt. Required when
                              non-interactive.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

RAW BODY FLAGS
  --data=<value>    Whole body as a JSON object. Field flags and --set apply over it.
  --file=<value>    Read the body from a JSON file; `-` reads stdin. Field flags and --set apply over it.
  --set=<value>...  Set one field by its dot path: path=value, or path:=json for JSON. Repeatable; applied after the
                    field flags, in order. A key that contains a dot is set through its parent: --set
                    'parent:={"a.b":"x"}'.

GLOBAL FLAGS
  --json  Format output as json.

OPTIONAL FIELD FLAGS
  --name=<value>  The new name of the team.

DESCRIPTION
  Update a team by id.

EXAMPLES
  $ zitadel team update <id> --data '{...}' --json

  $ zitadel team update <id> --file ./team.json
```

## `zitadel tests add`

Add end-to-end tests of the sign-in to this app.

```
USAGE
  $ zitadel tests add [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--dry-run]
    [--telemetry] [-f] [--skip-install]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -f, --force            Replace a test file that differs from this CLI's version of it.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --skip-install     Do not install the new dev dependencies.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Add end-to-end tests of the sign-in to this app.

  Writes playwright.config.mts, a test of the sign-in (e2e/sign-in.spec.ts) and a test that starts signed in
  (e2e/signed-in.spec.ts), wired to @zitadel/testing. Adds it and @playwright/test as dev dependencies, and a test:e2e
  script unless the app has one. Each test run boots its own Zitadel server and project. Supports Next.js apps. A file
  that differs from this CLI's version of it, including one an earlier CLI wrote, is refused unless --force replaces it.

EXAMPLES
  $ zitadel tests add

  $ zitadel tests add --skip-install
```

## `zitadel uninstall`

Remove managed files and local Zitadel state.

```
USAGE
  $ zitadel uninstall [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--dry-run] [-f]
    [--telemetry]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -f, --force            Remove the managed files and local state without the confirmation prompt. Required when
                         non-interactive.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Remove managed files and local Zitadel state.

ALIASES
  $ zitadel uninstall

EXAMPLES
  $ zitadel eject

  $ zitadel eject --dry-run

  $ zitadel eject --force
```

## `zitadel upgrade`

Upgrade this project to the latest Zitadel release.

```
USAGE
  $ zitadel upgrade [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--dry-run]
    [--telemetry]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --dry-run          Preview without mutating files or the platform.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Upgrade this project to the latest Zitadel release.

  Re-pins the project's exactly-pinned @zitadel/* packages with its own package manager, then runs the new release's
  doctor --fix to refresh generated files. Run it as npx @zitadel/cli@latest upgrade so the newest release does the
  upgrading.

EXAMPLES
  $ zitadel upgrade

  $ zitadel upgrade --dry-run
```

## `zitadel user create`

Create a user.

```
USAGE
  $ zitadel user create [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--dry-run] [--project <project-id>] [--telemetry] [--schema <value>] [--attributes
    <value>...] [--data <value> | --file <value>] [--set <value>...]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

REQUIRED FIELD FLAGS
  --attributes=<value>...  (required) Repeatable attributes entry: key=value for a string, key:=value for JSON. The
                           user's schema-defined content.
  --schema=<value>         (required) The ID of the schema that defines the content of `attributes`: the `id` that
                           `publishSchema` (`POST…

RAW BODY FLAGS
  --data=<value>    Whole body as a JSON object. Field flags and --set apply over it.
  --file=<value>    Read the body from a JSON file; `-` reads stdin. Field flags and --set apply over it.
  --set=<value>...  Set one field by its dot path: path=value, or path:=json for JSON. Repeatable; applied after the
                    field flags, in order. A key that contains a dot is set through its parent: --set
                    'parent:={"a.b":"x"}'.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Create a user.

EXAMPLES
  $ zitadel user create --schema <schema> --attributes <key>=<value> --json

  $ zitadel user create --data '{...}' --json

  $ zitadel user create --file ./user.json
```

## `zitadel user delete ID`

Delete a user by id.

```
USAGE
  $ zitadel user delete ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--dry-run] [-f] [--project <project-id>] [--telemetry]

ARGUMENTS
  ID  user id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                 Delete the user without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Delete a user by id.

EXAMPLES
  $ zitadel user delete <id> --force --json
```

## `zitadel user get ID`

Get one user by id.

```
USAGE
  $ zitadel user get ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--fields <value>]

ARGUMENTS
  ID  user id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one user by id.

EXAMPLES
  $ zitadel user get <id>

  $ zitadel user get <id> --json
```

## `zitadel user list`

List users.

```
USAGE
  $ zitadel user list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--limit <value>] [-a | --page-token <value>]
    [--fields <value>] [--filter <value>...] [--sort <value>] [--plain]

FLAGS
  -a, --all
      Fetch every page instead of one.

  -c, --cwd=<value>
      Project directory to operate on.

  -e, --env=<value>
      Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting platform's build (VERCEL_ENV,
      or Netlify's CONTEXT), then development.

  -n, --non-interactive
      Disable prompts. Required when scripting or running as an agent.

  -s, --server=<value>
      Override the resolved server URL.

  -v, --verbose
      Verbose logging.

  --[no-]color
      Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.

  --debug
      Debug logging.

  --env-file=<value>
      Read ZITADEL_* values from this file ahead of the process environment. A relative path is read from the current
      directory, not from --cwd. Cannot be combined with --env.

  --fields=<value>
      Fields to show and to return under --json, comma-separated dot-paths (e.g. id,attributes.email). Defaults to the
      command's own columns.

  --filter=<value>...
      Filter as field=operation:value (operation defaults to equals). Fields: created_at
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal), id
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal),
      identifier (starts_with), schema
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal),
      schema_object_type (equals|not_equals|contains), status
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal), team_id
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal),
      lifecycle_owner_team_id
      (equals|not_equals|contains|not_contains|less_than|less_than_or_equal|greater_than|greater_than_or_equal).

  --input=<value>
      The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names; positional arguments go
      under "args". Only the global flags may stand beside it.

  --limit=<value>
      Page size (server default 20, max 100).

  --page-token=<value>
      Continue from a previous page's next_page_token.

  --plain
      Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.

  --project=<project-id>
      Act on this project instead of the one the folder is linked to. The folder's project secret is sent only to its own
      project; any other is acted on as you, with your sign-in or with ZITADEL_TOKEN.

  --sort=<value>
      Sort as field:direction (asc|desc). Fields: created_at, id, schema, status, lifecycle_owner_team_id.

  --[no-]telemetry
      Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List users.

EXAMPLES
  $ zitadel user list --json

  $ zitadel user list --all --json

  $ zitadel user list --filter created_at=equals:<value> --sort created_at:desc
```

## `zitadel user update ID`

Update a user by id.

```
USAGE
  $ zitadel user update ID [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--dry-run] [-f] [--project <project-id>] [--telemetry] [--schema <value>]
    [--attributes <value>...] [--data <value> | --file <value>] [--set <value>...]

ARGUMENTS
  ID  user id

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                 Remove the fields set to null without the confirmation prompt. Required when
                              non-interactive.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

OPTIONAL FIELD FLAGS
  --attributes=<value>...  Repeatable attributes entry: key=value for a string, key:=value for JSON. The changed
                           attributes only.
  --schema=<value>         The ID of the schema the user follows after this patch: the `id` that `publishSchema` (`POST…

RAW BODY FLAGS
  --data=<value>    Whole body as a JSON object. Field flags and --set apply over it.
  --file=<value>    Read the body from a JSON file; `-` reads stdin. Field flags and --set apply over it.
  --set=<value>...  Set one field by its dot path: path=value, or path:=json for JSON. Repeatable; applied after the
                    field flags, in order. A key that contains a dot is set through its parent: --set
                    'parent:={"a.b":"x"}'.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Update a user by id.

EXAMPLES
  $ zitadel user update <id> --data '{...}' --json

  $ zitadel user update <id> --file ./user.json
```

## `zitadel variable get NAME`

Get one variable from the project.

```
USAGE
  $ zitadel variable get NAME [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [-e <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--preview] [--fields <value>]

ARGUMENTS
  NAME  Variable name to read.

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --preview               Read the preview value instead of the primary one.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Get one variable from the project.

EXAMPLES
  $ zitadel variable get GOOGLE_CLIENT_ID

  $ zitadel variable get API_URL --preview

  $ zitadel variable get GOOGLE_CLIENT_ID --json
```

## `zitadel variable list`

List the variables entered on the project.

```
USAGE
  $ zitadel variable list [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color] [-e
    <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--preview] [--fields <value>] [--plain]

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --preview               List the preview values instead of the primary ones.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  List the variables entered on the project.

EXAMPLES
  $ zitadel variable list

  $ zitadel variable list --preview

  $ zitadel variable list --json
```

## `zitadel variable resolve [DEPLOYMENT_ID]`

Show the variables a deployment froze, the live one by default.

```
USAGE
  $ zitadel variable resolve [DEPLOYMENT_ID] [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--telemetry] [--origin <value>] [--fields
    <value>] [--plain]

ARGUMENTS
  [DEPLOYMENT_ID]  The deployment to read; the live one when omitted.

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --fields=<value>        Fields to show and to return under --json, comma-separated dot-paths (e.g.
                              id,attributes.email). Defaults to the command's own columns.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --origin=<value>        The origin whose live deployment to read.
      --plain                 Tab-separated rows with no header, for piping. Implied when stdout is not a terminal.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Show the variables a deployment froze, the live one by default.

EXAMPLES
  $ zitadel variable resolve

  $ zitadel variable resolve --origin https://app.acme.com

  $ zitadel variable resolve dep_01KX5N7C9D2E7F0N9WD3P2E4YM6

  $ zitadel variable resolve --json
```

## `zitadel variable rm NAME`

Remove one variable from the project.

```
USAGE
  $ zitadel variable rm NAME [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug] [--color]
    [-e <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [-f] [--telemetry] [--preview]

ARGUMENTS
  NAME  Variable name to remove.

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -f, --force                 Remove the variable without the confirmation prompt. Required when non-interactive.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --preview               Remove the preview value alone, leaving the primary one standing.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Remove one variable from the project.

EXAMPLES
  $ zitadel variable rm GOOGLE_CLIENT_ID

  $ zitadel variable rm API_URL --preview

  $ zitadel variable rm GOOGLE_CLIENT_ID --force
```

## `zitadel variable set NAME [VALUE]`

Set one variable on the project.

```
USAGE
  $ zitadel variable set NAME [VALUE] [--json] [-c <value>] [-s <value>] [--input <value>] [-n] [-v] [--debug]
    [--color] [-e <value>] [--env-file <value>] [--project <project-id>] [--dry-run] [--telemetry] [--secret] [--as
    string|number|boolean] [--preview]

ARGUMENTS
  NAME     Variable name (letters, digits and underscores).
  [VALUE]  The value, for a plain (non-secret) variable.

FLAGS
  -c, --cwd=<value>           Project directory to operate on.
  -e, --env=<value>           Environment to run against, e.g. production. Defaults to ZITADEL_ENV, then the hosting
                              platform's build (VERCEL_ENV, or Netlify's CONTEXT), then development.
  -n, --non-interactive       Disable prompts. Required when scripting or running as an agent.
  -s, --server=<value>        Override the resolved server URL.
  -v, --verbose               Verbose logging.
      --as=<option>           [default: string] Store the value as this JSON type.
                              <options: string|number|boolean>
      --[no-]color            Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug                 Debug logging.
      --dry-run               Preview without mutating files or the platform.
      --env-file=<value>      Read ZITADEL_* values from this file ahead of the process environment. A relative path is
                              read from the current directory, not from --cwd. Cannot be combined with --env.
      --input=<value>         The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                              positional arguments go under "args". Only the global flags may stand beside it.
      --preview               Write the preview value alone, leaving the primary one as it is.
      --project=<project-id>  Act on this project instead of the one the folder is linked to. The folder's project
                              secret is sent only to its own project; any other is acted on as you, with your sign-in or
                              with ZITADEL_TOKEN.
      --secret                Store the value encrypted. It can be replaced later but never read back.
      --[no-]telemetry        Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Set one variable on the project.

EXAMPLES
  $ zitadel variable set GOOGLE_CLIENT_ID 1234.apps.googleusercontent.com

  $ zitadel variable set GOOGLE_CLIENT_SECRET --secret < secret.txt

  $ zitadel variable set SESSION_TTL 3600 --as number

  $ zitadel variable set API_URL https://preview.acme.com --preview
```

## `zitadel version`

Show the CLI version.

```
USAGE
  $ zitadel version [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--telemetry]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Show the CLI version.
```

## `zitadel which`

Show which plugin a command is in.

```
USAGE
  $ zitadel which [--json] [-c <value>] [--input <value>] [-n] [-v] [--debug] [--color] [--telemetry]

FLAGS
  -c, --cwd=<value>      Project directory to operate on.
  -n, --non-interactive  Disable prompts. Required when scripting or running as an agent.
  -v, --verbose          Verbose logging.
      --[no-]color       Colorize human output. Disable with --no-color; NO_COLOR and FORCE_COLOR are honored too.
      --debug            Debug logging.
      --input=<value>    The whole invocation as JSON: inline, '@file.json' or '-' for stdin. Keys are flag names;
                         positional arguments go under "args". Only the global flags may stand beside it.
      --[no-]telemetry   Send anonymous usage analytics. Disable with --no-telemetry.

GLOBAL FLAGS
  --json  Format output as json.

DESCRIPTION
  Show which plugin a command is in.
```
<!-- commandsstop -->

</details>

## Links

- Repository: [github.com/zitadel/nextgen](https://github.com/zitadel/nextgen)
- Issues: [github.com/zitadel/nextgen/issues](https://github.com/zitadel/nextgen/issues)
