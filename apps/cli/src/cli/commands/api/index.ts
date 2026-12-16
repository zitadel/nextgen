import { Args, Flags } from "@oclif/core";
import { z } from "zod";

import { ApiCall, type PathValues } from "@/cli/core/crud/api-call";
import {
  type ApiRequest,
  createZitadelClient,
  InvalidError,
  Operation,
  OperationService,
  type Target,
  UnauthorizedError,
  type ZitadelClient,
} from "@/lib/backend";
import { ZitadelError } from "@/lib/errors";
import { Output } from "@/lib/ui";
import { LocalRuntime, ZitadelRuntime } from "@/lib/server";
import { SignIn } from "@/lib/sign-in";
import { CommandGroups } from "@/cli/commands/groups";
import { type Admitted, CREDENTIALS, type CommandResult, nonBlankString } from "@/cli/core";
import { wordedError } from "@/cli/core/advice";
import { reads, type Refused } from "@/cli/core/flags";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import type { Suggested } from "@/lib/suggestion";
import { json, prose } from "@/lib/oclif/rendering";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { Runtime } from "@/lib/runtime";
import { Promptable } from "@/cli/core/promptable";
import { Destructive } from "@/cli/core/destructive";
import { ChangeCommand } from "@/cli/commands/bases";
import { OnAProject } from "@/cli/commands/on-a-project";
import { Telemetered } from "@/cli/telemetry/telemetered";

/** The HTTP methods `zitadel api` sends. */
const HTTP_METHODS = ["GET", "POST", "PUT", "PATCH", "DELETE"] as const;

/**
 * The HTTP method `-X` names, in any case as curl takes it: oclif's `options`
 * would refuse `-X delete`, so the value is upper-cased before the set decides
 * it. It refuses a method the CLI does not send.
 */
const METHOD = {
  schema: z
    .string()
    .transform((method) => {
      return method.toUpperCase();
    })
    .pipe(z.enum(HTTP_METHODS)),
  refusal: {
    message: `-X {value} is not one of ${HTTP_METHODS.join(", ")}`,
  },
} as const satisfies Refused<string>;

const UNCALLABLE_REFUSAL = {
  message: "{reason}",
  hint: "Call it from the app it belongs to, through the SDK; the api ls command marks what the CLI can call.",
  next: [{ id: "api:ls" }],
} as const satisfies Refusal;

/** How a call that reads the person who makes it is refused when nobody signed in at the server. */
const NOT_SIGNED_IN_REFUSAL = {
  code: "E_CREDENTIAL_MISSING",
  message: "{operation} is called as you, and you are not signed in to {server}",
  hint: "Sign in at {server} in a terminal first. A project secret is no person.",
  next: [{ id: "login" }],
} as const satisfies Refusal;

/** How `--project` is refused on a call that reads the person who makes it, which names no project. */
const PROJECT_FOR_PERSON_REFUSAL = {
  message:
    "{operation} reads the person who calls it, not a project, so --project has nothing to name",
  hint: "Leave out --project.",
} as const satisfies Refusal;

const PROJECT_FOR_PLATFORM_REFUSAL = {
  message: "{operation} acts on the platform, not a project, so --project has nothing to name",
  hint: "Leave out --project.",
} as const satisfies Refusal;

const PERSON_ON_A_PROJECT_REFUSAL = {
  message:
    "{operation} reads a project's own signed-in user, which you are not: you are read on the platform",
  hint: "Run `zitadel api {platform}` instead.",
} as const satisfies Refusal;

const NOTHING_TO_PAGE_REFUSAL = {
  message: "{operation} does not page, so --paginate has nothing to follow",
  hint: "Leave out --paginate.",
} as const satisfies Refusal;

const FORCE_REQUIRED_REFUSAL = {
  code: "E_CONFIRMATION_REQUIRED",
  message: "Cannot call {operation} without --force in non-interactive mode",
  hint: "Ask a person first: {question} Once they agree, run the same command again, with its --field values or the pipe into --file, and add --force.",
  details: { question: "{question}" },
} as const satisfies Refusal;

/**
 * The operation an operation id or a path names, or the refusal that says how to
 * list them.
 */
function resolveTarget(ref: string, method?: string): Target {
  try {
    return Operation.named(ref, method);
  } catch (error) {
    if (error instanceof InvalidError) {
      const worded = wordedError(error);
      throw new ZitadelError("E_VALIDATION", error.message, {
        hint: worded instanceof ZitadelError ? worded.hint : undefined,
        nextCommands: [
          {
            id: "api:ls",
            flags: { json: true },
          },
        ],
      });
    }
    throw error;
  }
}

/**
 * The operation the command line points at: an operation id or a path, with
 * `-X` choosing among a path's methods. It refuses one the spec does not have
 * and one the CLI cannot call, because only an end user's session cookie
 * authenticates it. `undefined` is an operation left to be chosen from a list.
 */
export function readOperation(
  ref: string | undefined,
  method: string | undefined,
): Target | undefined {
  if (ref === undefined) {
    return undefined;
  }
  const target = resolveTarget(ref, method);
  const reason = target.operation.uncallable;
  if (reason !== undefined) {
    throw refusalError(UNCALLABLE_REFUSAL, {
      reason,
    });
  }
  return target;
}

/**
 * Refuses `--paginate` on an operation with no cursor to follow. One still to
 * be chosen takes it, because only callable paging operations are then offered.
 */
export function refuseUnpaged(target: Target | undefined, paginate: boolean): void {
  if (paginate && target !== undefined && target.operation.paging === null) {
    throw refusalError(NOTHING_TO_PAGE_REFUSAL, {
      operation: target.operation.id,
    });
  }
}

/**
 * Every path parameter's value the command line gives: from the path itself
 * when the target was a path, else from the words after the operation in the
 * order the path has them, with a `project_id` left out filled from the project
 * at hand. It refuses a word too many, and one given both in the path and as an
 * argument. The names still without a value are asked for, so they are
 * reported rather than refused.
 */
function pathValuesFromWords(
  target: Target,
  argv: readonly string[],
  named: boolean,
  projectId: string | undefined,
): PathValues {
  return ApiCall.to(target).pathValues(argv.slice(named ? 1 : 0), projectId);
}

/**
 * `--field` and `--file` laid over the operation's schema, each typed by it.
 * It refuses a field the operation does not take, a value of the wrong type, a
 * body on an operation that takes none, and `--file -` with nothing piped in.
 */
async function requestOf(
  target: Target,
  flags: Readonly<{
    field?: readonly string[];
    file?: string;
  }>,
  projectId: string | undefined,
  retry: Suggested,
): Promise<ApiRequest> {
  return ApiCall.to(target).request({
    fields: flags.field ?? [],
    input: await ApiCall.readInput(flags.file, retry),
    projectId,
  });
}

/**
 * What a person is asked before a destructive call: the operation, the
 * project it acts on and the server.
 *
 * @param operation - The operation.
 * @param projectId - The project the call's path names, or the CLI's own.
 * @param server - The server it goes to.
 * @returns The question.
 */
function questionOf(operation: Operation, projectId: string | undefined, server: string): string {
  const where = projectId === undefined ? "" : ` in project ${projectId}`;
  return [
    `Call ${operation.id}${where} on ${server.replace(/^https?:\/\//, "")}?`,
    ...(operation.summary === "" ? [] : [`${operation.summary}.`]),
  ].join(" ");
}

/**
 * Refuses a destructive call nobody can be asked about. An operation that
 * deletes, revokes or rolls back asks first; with a body it cannot name a
 * retry, since a body can hold a secret or have come from a pipe a rerun of
 * the command alone would not have, so the refusal says what to do instead. A
 * dry run calls nothing, so it asks nothing.
 *
 * @param request - The call.
 * @param run - Whether the run may be asked, forced or only previews.
 * @param question - What a person would be asked, which the refusal repeats.
 */
export function refuseUnforced(
  request: ApiRequest,
  run: { dryRun: boolean; nonInteractive: boolean; force: boolean },
  question: string,
): void {
  const asks =
    request.operation.destructive &&
    request.body !== undefined &&
    run.nonInteractive &&
    !run.force &&
    !run.dryRun;
  if (asks) {
    throw refusalError(FORCE_REQUIRED_REFUSAL, {
      operation: request.operation.id,
      question,
    });
  }
}

/** A shell word, single-quoted. */
function quote(value: string): string {
  return `'${value.replaceAll("'", "'\\''")}'`;
}

/**
 * The api command — call any operation of the Zitadel API with the server and
 * credential every other command uses: the escape hatch for what no
 * resource command covers yet, as `gh api` and `vercel api` are for theirs.
 * The server and the secret come from the same environment, so the secret
 * only ever goes to the server its project belongs to; without one that
 * fits, the call goes as you, with the sign-in the login command kept for that
 * server.
 *
 * The operations are the spec's (`@zitadel/api/generated/operations`), so an
 * operation is named by its `operationId` or found by its path, a field is
 * typed by the operation's schema, and `--paginate` knows where the cursor
 * goes. `--json`'s `data` is the response body as the API reference documents
 * it. An operation that deletes, revokes or rolls back asks first, as the
 * command that covers it does.
 */
export default class Api extends Telemetered(
  Destructive(
    Promptable(OnAProject(ChangeCommand)),
    "Call an operation that deletes, revokes or rolls back without the confirmation prompt. Required when non-interactive.",
  ),
) {
  static override description =
    "Call any operation of the Zitadel API, with this project's server and project secret, or as you, after login.";
  static override group = CommandGroups.apiAndEvents;
  static override readonly headline = "operation";
  static override groupOrder = 2;

  static override examples = [
    "<%= config.bin %> api queryUsers -F limit=5",
    "<%= config.bin %> api getUser user_01JZ8Y3V4Q0K7N2M5P6R8S9T0W",
    "<%= config.bin %> api updateUser user_01JZ8Y3V4Q0K7N2M5P6R8S9T0W -F attributes.age=1",
    "<%= config.bin %> api /projects/proj_01JZ8Y3V4Q0K7N2M5P6R8S9T0X/users/user_01JZ8Y3V4Q0K7N2M5P6R8S9T0W/teams --json",
    "<%= config.bin %> api listEvents -F category=auth --paginate --json",
    "<%= config.bin %> api createTeam -F name=Support --dry-run",
    "<%= config.bin %> api createTeam --file - < team.json",
  ];
  /** The path parameters follow the operation as further arguments. */
  static override strict = false;
  static override args = {
    operation: Args.string({
      description:
        "An operationId (queryUsers) or a path (/projects/proj_…/users/query), then the path parameters. Omit it to choose one.",
    }),
  };
  static override flags = {
    method: Flags.custom<string>({
      helpValue: HTTP_METHODS.join("|"),
      parse: reads(METHOD),
    })({
      char: "X",
      description: "The HTTP method, to choose among a path's operations.",
    }),
    field: Flags.string({
      char: "F",
      description:
        "A field: name=value, or name:=json for JSON, typed by the operation's schema. A query parameter's name sets it; any other name is a dot path into the body. Repeatable.",
      multiple: true,
      multipleNonGreedy: true,
    }),
    file: nonBlankString({
      description: "Read the JSON body from a file, or from stdin with -. --field lays over it.",
    }),
    paginate: Flags.boolean({
      description:
        "Follow next_page_token to the last page, and answer with every page's items in one list.",
    }),
  };

  /** The operation this run calls, once it is known; whether it reads or changes decides how it may act as you. */
  private calling: Operation | undefined;

  /**
   * No operation is called help, so the word asks for this command's help as
   * `--help` does. It answers before the run is admitted, because help needs
   * neither a resolved server nor an operation, and the operation this command
   * requires would refuse `help` as a name it does not know. Only the command's
   * name is needed for the envelope: `toMeta` would also open telemetry and the
   * first-run notice, which `--help` does not. The result is built here, as the
   * run was not admitted, so it has no directory of its own to put back.
   */
  protected override async answeredEarly(): Promise<CommandResult | undefined> {
    const { args, flags } = await this.parseOnce();
    if (args.operation?.toLowerCase() !== "help") {
      return undefined;
    }
    this.meta = {
      ...this.meta,
      command: this.id ?? this.meta.command,
    };
    if (!this.jsonEnabled()) {
      await this.config.runCommand("help", [Api.id]);
    }

    return {
      status: "ok",
      data: {},
      pretty: prose(""),
      summary: {
        title: "Done",
        sections: [],
      },
      next: this.jsonEnabled()
        ? {
            commands: [
              this.suggestWith(typeof flags.cwd === "string" ? { cwd: flags.cwd } : {})({
                id: "api:ls",
              }),
            ],
          }
        : undefined,
    };
  }

  /**
   * Says what the command would call, without calling it. Prints the cURL
   * command that sends the request. The project secret is never written out: an
   * operation that needs it reads it from `$ZITADEL_PROJECT_SECRET`, as the API
   * reference's cURL samples do, in double quotes so the shell expands it.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The result of the dry run.
   */
  protected async preview({ args, argv, flags }: Admitted<typeof Api>): Promise<CommandResult> {
    const { server, projectId, target, built, asYou } = await this.prepared({ args, flags });
    const request = ApiCall.to(target).fill(
      built,
      await this.pathValues(
        target,
        pathValuesFromWords(target, argv, args.operation !== undefined, projectId),
      ),
    );
    const curl = prose(
      [
        `curl -X ${request.operation.method} ${quote(request.operation.urlOn(server, request))}`,
        ...(asYou
          ? ["-H 'Authorization: Bearer <your access token>'"]
          : request.operation.auth === "secret"
            ? ['-H "Authorization: Bearer $ZITADEL_PROJECT_SECRET"']
            : []),
        ...(request.body === undefined
          ? []
          : ["-H 'Content-Type: application/json'", `-d ${quote(JSON.stringify(request.body))}`]),
      ].join(" \\\n  "),
    );
    const title = `Would call ${request.operation.id} (dry run)`;

    return {
      status: "ok",
      data: {
        title,
        dry_run: true,
        operation: request.operation.id,
        method: request.operation.method,
        url: request.operation.urlOn(server, request),
        ...(request.body === undefined
          ? {}
          : {
              body: request.body,
            }),
      },
      pretty: curl,
      summary: {
        title,
        sections: [],
        lines: curl.text.split("\n"),
      },
    };
  }

  /**
   * Calls the operation. The question a person is asked is the one a refusal
   * hands to whoever must ask them.
   *
   * A JSON body is spelled the way JSON spells a control character, because
   * this is the command a script pipes into `jq`: the terminal spelling would
   * write `\x9b` for a C1 character, which is not an escape JSON has, and the
   * body would not parse. A text body and the note about an empty one are a
   * person's to read, so they take the spelling a person reads. The body is
   * the server's, not the CLI's, so the ending writes it as it came instead of
   * folding it to the width of the terminal.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The result of the call.
   */
  protected async apply({ args, argv, flags }: Admitted<typeof Api>): Promise<CommandResult> {
    const { server, projectId, client, target, built, asYou } = await this.prepared({
      args,
      flags,
    });
    const { operation } = target;
    // The project the call acts on is the one its path names, which an
    // argument or the path itself may set apart from the CLI's own.
    const words = pathValuesFromWords(target, argv, args.operation !== undefined, projectId);
    refuseUnforced(
      built,
      this.meta,
      questionOf(operation, words.values.project_id ?? projectId, server),
    );
    const values = await this.pathValues(target, words);
    const question = questionOf(operation, values.project_id ?? projectId, server);
    const request = ApiCall.to(target).fill(built, values);
    const url = operation.urlOn(server, request);

    this.info(`${operation.method} ${escapeControlCharacters(String(url))}`);
    const destructive = operation.destructive;
    const consent = destructive
      ? await this.consent({
          verb: "call",
          name: `call ${operation.id}`,
          message: question,
          ...(request.body === undefined
            ? {}
            : {
                retry: undefined,
              }),
        })
      : undefined;
    if (destructive && consent === undefined) {
      return this.cancelled("call", [`${operation.id} was not called.`]);
    }
    const operationService = new OperationService(client);
    const response = await (flags.paginate
      ? operationService.callAll(request)
      : operationService.call(request)
    ).catch((error: unknown) => {
      if (error instanceof UnauthorizedError && asYou) {
        throw new ZitadelError("E_AUTH", error.message, {
          hint: `${server} did not accept your sign-in for ${operation.id}. Either the sign-in ended, and signing in again fixes it, or the operation takes only a project secret, ${CREDENTIALS.project}, which no sign-in stands in for.`,
          details: {
            server,
          },
          nextCommands: [{ id: "login" }],
        });
      }
      if (error instanceof UnauthorizedError && operation.auth === "secret") {
        throw new ZitadelError("E_AUTH", error.message, {
          hint: `${server} did not accept the ${CREDENTIALS.project} sent with this call. It must be the secret of the project on that server: check ZITADEL_URL and ${CREDENTIALS.project} in the environment, or pick one with --env or --env-file.`,
          details: {
            server,
          },
        });
      }
      throw error;
    });

    if (response.body === undefined) {
      return {
        status: "ok",
        data: null,
        verbatim: true,
        ...(Output.screen ? {} : { pretty: prose("") }),
        summary: {
          title: `No content (${response.status})`,
          sections: [],
        },
      };
    }
    const pretty = typeof response.body === "string" ? prose(response.body) : json(response.body);

    return {
      status: "ok",
      data: response.body,
      verbatim: true,
      ...(Output.screen ? {} : { pretty }),
      summary: {
        title: `Called ${operation.id}`,
        sections: [],
        lines: pretty.text.split("\n"),
      },
    };
  }

  /**
   * Everything a call needs before it is made or only described: the operation
   * chosen, the server and project it is about, and the request as asked for.
   * A body is not repeated in a suggestion,
   * since it can hold a secret, or have come from a pipe a rerun of the
   * command alone would not have.
   *
   * @param input - The flags and arguments the command accepts.
   * @returns The operation, where it goes, and the request as asked for.
   */
  private async prepared({ args, flags }: Pick<Admitted<typeof Api>, "args" | "flags">) {
    const named = readOperation(args.operation, flags.method);
    refuseUnpaged(named, flags.paginate);

    const target = named ?? resolveTarget(await this.chooseOperation(flags.paginate));
    const { operation } = target;
    this.annotate({
      operation: operation.id,
      is_paginated: flags.paginate,
    });
    const { server, projectId, client, asYou } = await this.reach(operation);

    const built = await requestOf(
      target,
      flags,
      projectId,
      await this.again("api", {
        with: { file: "<path>" },
        without: ["field"],
      }),
    );
    return {
      server,
      projectId,
      client,
      target,
      built,
      asYou,
    };
  }

  /**
   * The server, project and client a call to `operation` uses. One that needs
   * the project secret connects as every project command that takes
   * `--project` does: with the folder's secret for its own project, else as
   * you, signed in with `zitadel login`, on the project `--project` names
   * or, for a read, the folder's, never the platform unasked. It is refused, naming
   * the variable, when neither is there: the secret is never sent to a server
   * its project did not name. One that reads the person signed in goes as you
   * to the server the environment names, else the cloud, and is refused when
   * nobody signed in there or `--project` names a project. One that needs no
   * credential runs anywhere: against the project's server when the
   * environment names one, else against the cloud, on the project
   * `--project` names, else the folder's, else none.
   */
  private async reach(operation: Operation): Promise<
    Readonly<{
      server: string;
      projectId: string | undefined;
      client: ZitadelClient;
      asYou: boolean;
    }>
  > {
    this.calling = operation;
    if (operation.auth === "secret" && !operation.asYou) {
      const { server, projectId, client, asYou } = await this.connect();
      return { server, projectId, client, asYou: asYou === true };
    }
    // A person's own operation on a project's path reads that project's
    // user, signed in on its own login; you, signed in with `zitadel login`,
    // are read by the platform's own operation (ADR 101).
    const platform = operation.auth === "person" ? operation.onThePlatform : undefined;
    if (platform !== undefined) {
      throw refusalError(PERSON_ON_A_PROJECT_REFUSAL, {
        operation: operation.id,
        platform: platform.id,
      });
    }
    if (operation.asYou && this.projectFlag !== undefined) {
      throw refusalError(
        operation.auth === "person" ? PROJECT_FOR_PERSON_REFUSAL : PROJECT_FOR_PLATFORM_REFUSAL,
        { operation: operation.id },
      );
    }
    const { values } = this.environment;
    const named = values.ZITADEL_URL?.value;
    const server = await LocalRuntime.addressFor(this.cwd, named ?? ZitadelRuntime.DEFAULT);
    const token = operation.asYou
      ? await this.personToken(named ?? ZitadelRuntime.DEFAULT, values.ZITADEL_URL?.source)
      : undefined;
    if (operation.asYou && token === undefined) {
      throw refusalError(NOT_SIGNED_IN_REFUSAL, {
        operation: operation.id,
        server: named ?? ZitadelRuntime.DEFAULT,
      });
    }
    if (token !== undefined) {
      this.meta.source ||= named ?? ZitadelRuntime.DEFAULT;
    }
    // What is called as you here is the platform's, which names no project
    // (`getMyPlatformUser`, `getPlatformIdp`); the project secret is never
    // sent to `/platform`.
    const projectId = operation.asYou
      ? undefined
      : (this.projectFlag ?? (named === undefined ? undefined : values.ZITADEL_PROJECT_ID?.value));
    this.ui.ranAgainst(projectId, server);
    return {
      server,
      projectId,
      client: createZitadelClient({
        userAgent: Runtime.current().userAgent(),
        baseUrl: server,
        token,
        signal: this.signal,
      }),
      asYou: token !== undefined,
    };
  }

  /**
   * Whether this call changes the project: what the operation it calls does,
   * so a read may act as you on the folder's project, and a
   * change only on the one `--project` names.
   *
   * @returns Whether the operation changes anything.
   */
  protected override changesProject(): boolean {
    return this.calling?.readOnly !== true;
  }

  /**
   * Choose an operation the CLI can call: its part of the API, then the
   * operation. One that needs the project secret is offered only where the
   * environment has one or you signed in at its server, and one that reads
   * the person who calls it only where you signed in.
   */
  private async chooseOperation(paginate: boolean): Promise<string> {
    const signedIn = await this.signedIn();
    const hasSecret = this.environment.values[CREDENTIALS.project] !== undefined || signedIn;
    const callable = Operation.all().filter((operation) => {
      return (
        operation.uncallable === undefined &&
        (!paginate || operation.paging !== null) &&
        (operation.auth !== "secret" || operation.asYou || hasSecret) &&
        (!operation.asYou || signedIn)
      );
    });
    const retry = this.suggest({
      id: "api:ls",
      flags: { json: true },
    });
    const tags = [
      ...new Set(
        callable.map((operation) => {
          return operation.tag;
        }),
      ),
    ];
    const tag = await this.ask.select({
      name: "operation",
      message: "Which part of the API would you like to use?",
      retry,
      options: tags.map((value) => {
        return {
          value,
          label: value,
        };
      }),
    });
    return this.ask.select({
      name: "operation",
      message: "Which operation would you like to run?",
      retry,
      options: callable
        .filter((operation) => {
          return operation.tag === tag;
        })
        .map((operation) => {
          return {
            value: operation.id,
            label: `${operation.method} ${operation.path}`,
            hint: operation.summary,
          };
        }),
    });
  }

  /**
   * Every path parameter's value, asking for the ones the command line left
   * out. The path parameters follow the operation as arguments the command does
   * not declare one by one, so the run is repeated as typed with them added.
   *
   * @param target - The operation being called.
   * @param pathValues - The values the command line gave, and the names it left out.
   * @returns Each parameter's value by name.
   */
  private async pathValues(
    target: Target,
    { values, missing }: PathValues,
  ): Promise<Readonly<Record<string, string>>> {
    const filled: Record<string, string> = { ...values };
    const placeholders = missing.map((each) => {
      return `<${each}>`;
    });
    for (const name of missing) {
      filled[name] = await this.ask.text({
        name,
        message: `What is the value of ${name}?`,
        retry: await this.rerun({ arguments: [target.operation.id, ...placeholders] }),
        parse: (value: string) => {
          const typed = value.trim();
          if (typed === "") {
            return {
              ok: false as const,
              problem: `${name} cannot be empty`,
            };
          }
          return {
            ok: true as const,
            value: typed,
          };
        },
      });
    }
    return filled;
  }

  /**
   * Whether you signed in with `zitadel login` at the server the environment
   * names, else the cloud.
   *
   * @returns Whether a sign-in is kept for it.
   */
  private async signedIn(): Promise<boolean> {
    const named = this.environment.values.ZITADEL_URL?.value ?? ZitadelRuntime.DEFAULT;
    const stored = await SignIn.findAt(named, { env: this.env, signal: this.signal })?.stored();
    return stored !== undefined;
  }
}
