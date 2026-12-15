import { Args, Flags } from "@oclif/core";
import type { Parsed } from "@zitadel/config/idp";

import { previewVerdict } from "@/cli/commands/preview";
import { type Variable, VariableService, VariableWrite } from "@/lib/backend";
import { errorMessage, toZitadelError, ZitadelError } from "@/lib/errors";
import { CommandGroups } from "@/cli/commands/groups";
import type { Admitted, CommandResult } from "@/cli/core";
import { dryRunResult } from "@/cli/core/crud/shared";
import { wordedError } from "@/cli/core/error-support";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { Tabulatable } from "@/cli/core/tabulatable";
import { readingFrom, type SuggestInput, WHAT_CHANGED } from "@/lib/suggestion";
import { runsInCi } from "@/lib/telemetry/dimensions/ci-provider";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { VariableView, type VariableType } from "@/lib/variable";
import { warnings } from "@/lib/ui";
import { variableNameArg } from "./name";
import { Promptable } from "@/cli/core/promptable";
import { ChangeCommand } from "@/cli/commands/bases";
import { Telemetered } from "@/cli/telemetry/telemetered";

/** How a secret asked to be stored as another type is refused. */
const SECRET_AS_STRING_REFUSAL = {
  message: "A secret is stored as a string.",
  hint: "Drop --as, or drop --secret for a non-credential number or boolean.",
} as const satisfies Refusal;

/** How a secret given on the command line, where it would reach shell history, is refused. */
const SECRET_VALUE_REFUSAL = {
  message: "A secret value is not given on the command line.",
  hint: "Drop the value and pipe it in, or let the prompt ask for it.",
} as const satisfies Refusal;

/** How a value that does not parse as the type `--as` names is refused. */
const VALUE_TYPE_REFUSAL = {
  message: '"{value}" is not a valid {as} value.',
  hint: "A boolean variable is exactly true or false, and a number is a JSON number such as 5, -1.5 or 1e3. Pass --as string to keep it as text.",
} as const satisfies Refusal;

/**
 * What the store holds for one name of one kind, as a read reports it. A kind
 * the name has no value for is `held: false` rather than omitted, so the output
 * tells an empty value apart from a withdrawn one. A secret is `held` without a
 * value: the platform never discloses one.
 */
type KindState =
  | {
      held: "unknown";
    }
  | {
      held: false;
    }
  | {
      held: true;
      secret: true;
    }
  | {
      held: true;
      secret: false;
      value: string | number | boolean;
    };

/** A kind the write stored but whose value afterwards nobody could read. */
const UNKNOWN_STATE: KindState = {
  held: "unknown",
};

function stateOf(variable: Variable | undefined): KindState {
  if (variable === undefined) {
    return {
      held: false,
    };
  }
  return variable.secret
    ? {
        held: true,
        secret: true,
      }
    : {
        held: true,
        secret: false,
        value: variable.value as string | number | boolean,
      };
}

/**
 * One kind rendered for a terminal: a secret prints its marker rather than a
 * value, and a kind the name has no value for reads as `(not set)` so it is not
 * mistaken for an empty value. The render boundary escapes what it prints.
 */
function stateCell(state: KindState): string {
  if (state.held === "unknown") {
    return "(unknown)";
  }
  if (!state.held) {
    return "(not set)";
  }
  return VariableView.held(
    state.secret
      ? {
          secret: true,
        }
      : {
          secret: false,
          value: state.value,
        },
  );
}

/**
 * The input of the scripted form to suggest when a run supplied no value, or
 * the write a dry run stood in for, with the value it was given.
 *
 * It carries the write the run actually made and the type it stored. Dropping
 * any of them would hand back a command that writes a credential as a readable
 * value, stores a number as a string, or writes the wrong kind.
 *
 * @param name - The variable.
 * @param write - The write the run made.
 * @param type - The type it stored.
 * @param value - The value the run was given, if any.
 * @returns What `variable set` is suggested with.
 */
function pipeInput(
  name: string,
  write: VariableWrite,
  type: VariableType,
  value?: string,
): SuggestInput<"variable:set"> {
  return {
    args: { name, value },
    flags: write.secret
      ? { secret: true, preview: write.preview }
      : {
          as: type === "string" ? undefined : type,
          preview: write.preview,
        },
  };
}

/**
 * `zitadel variable set NAME [VALUE]` — enter or replace one variable on the
 * project.
 *
 * A plain value may be given on the command line; a secret never can. A secret
 * is prompted for, or read from stdin when scripting, so a credential cannot
 * land in shell history, a process listing, or CI logs. `--secret` stores it
 * encrypted under the project's own key, after which it can be replaced but
 * never read back (ADR 062 §7).
 *
 * Without `--preview` the platform's default applies: a plain value is stored
 * for both kinds, so primary and preview deploys both see it, and a secret for
 * the primary kind only, removing any preview value so a preview never keeps a
 * plaintext copy. `--preview` writes the preview kind alone.
 */
export default class VariableSet extends Telemetered(Tabulatable(Promptable(ChangeCommand))) {
  static override description = "Set one variable on the project.";
  static override group = CommandGroups.projectSettings;
  static override groupOrder = 4;

  static override examples = [
    "<%= config.bin %> variable set GOOGLE_CLIENT_ID 1234.apps.googleusercontent.com",
    "<%= config.bin %> variable set GOOGLE_CLIENT_SECRET --secret < secret.txt",
    "<%= config.bin %> variable set SESSION_TTL 3600 --as number",
    "<%= config.bin %> variable set API_URL https://preview.acme.com --preview",
  ];
  /**
   * `ignoreStdin` on `value` keeps oclif from folding piped input into the
   * argument: a secret and a scripted plain value both arrive on stdin, which
   * this command reads itself through `input`.
   */
  static override args = {
    name: variableNameArg({
      required: true,
      description: "Variable name (letters, digits and underscores).",
    }),
    value: Args.string({
      required: false,
      ignoreStdin: true,
      description: "The value, for a plain (non-secret) variable.",
    }),
  };
  static override flags = {
    secret: Flags.boolean({
      default: false,
      description: "Store the value encrypted. It can be replaced later but never read back.",
    }),
    as: Flags.option({
      options: VariableView.TYPES,
      default: "string",
      description: "Store the value as this JSON type.",
    })(),
    preview: Flags.boolean({
      default: false,
      description: "Write the preview value alone, leaving the primary one as it is.",
    }),
  };

  /**
   * Says what the write would store, before the connection and without the
   * value, which may be a credential. It runs before the connection, as the
   * resource commands do it: what it says is read off the flags alone, so
   * asking for a credential to say it would refuse a dry run that has
   * everything it needs. It follows the resource commands' dry-run contract,
   * plus what this write would store. The suggested real write carries what
   * this run was given: a value typed here is kept, and one that was to be
   * piped is piped again.
   *
   * @param input.args - The arguments the command accepts.
   * @param input.flags - The flags the command accepts.
   * @returns The envelope of the dry run.
   */
  protected async preview({ args, flags }: Admitted<typeof VariableSet>): Promise<CommandResult> {
    const write = this.checked({ args, flags });

    const real = pipeInput(args.name, write, flags.as, args.value);
    const preview = dryRunResult({
      verb: "set",
      topic: "variable",
      id: args.name,
      clause: [
        "on the project",
        ...(write.secret ? ["(secret)"] : []),
        ...(flags.as === "string" ? [] : [`as ${flags.as}`]),
        ...(write.preview ? ["(preview)"] : []),
      ].join(" "),
      next:
        args.value === undefined
          ? readingFrom(this.suggest({ id: "variable:set", ...real }), "value.txt")
          : this.suggest({ id: "variable:set", ...real }),
    });

    return {
      ...preview,
      data: {
        ...(preview.data as object),
        name: args.name,
        type: flags.as,
        secret: write.secret,
        kinds: write.kinds,
      },
    };
  }

  /**
   * Writes the variable, asking for its value when none was given. A plain
   * value given on the command line is used as it is. Otherwise the value is
   * prompted for, or piped in when scripting. The prompt is masked when the
   * value is to be stored as a secret, so it does not stay on screen or in a
   * scrollback buffer. An empty string is a value the scalar schema accepts;
   * only an absent input is an error. The scope `this.suggest` appends must
   * precede the stdin redirection, so the retry is spelled through
   * `readingFrom`. A kind the write stored but nobody could read back
   * afterwards is reported as unknown, not as empty: the value is on the
   * project either way, and saying it holds nothing would be wrong. The
   * `preview` command skips other environments, and a CI build that names
   * none, so it is suggested only when it would run.
   *
   * @param input.args - The arguments the command accepts.
   * @param input.flags - The flags the command accepts.
   * @returns The envelope of the run.
   */
  protected async apply({ args, flags }: Admitted<typeof VariableSet>): Promise<CommandResult> {
    const write = this.checked({ args, flags });

    const variableService = await this.service(VariableService);

    const question = {
      name: `value for ${args.name}`,
      message: `What should the value of ${args.name} be?`,
      stdin: true,
      retry: readingFrom(
        this.suggest({ id: "variable:set", ...pipeInput(args.name, write, flags.as) }),
        "value.txt",
      ),
      parse: (raw: string): Parsed<string | number | boolean> => {
        const parsed = VariableView.parse(raw, flags.as);
        if (parsed.ok) {
          return parsed;
        }

        const hint = toZitadelError(wordedError(parsed.error, "")).hint;

        return {
          ok: false,
          problem: hint === undefined ? parsed.problem : `${parsed.problem} ${hint}`,
        };
      },
    };
    const value = write.secret
      ? await this.ask.secret(question)
      : await this.ask.text({
          ...question,
          ...(args.value === undefined ? {} : { given: args.value }),
        });

    const written = await variableService.set(args.name, value, write);
    this.annotate({
      is_secret: write.secret,
    });

    switch (written.outcome) {
      case "needs-secret-preview": {
        throw new ZitadelError(
          "E_VALIDATION",
          `${args.name} is a secret, so its preview value must be one too.`,
          {
            hint: "Set the preview value with --secret, piped in or prompted for.",
            nextCommands: [
              readingFrom(
                this.suggest({
                  id: "variable:set",
                  args: { name: args.name },
                  flags: { secret: true, preview: true },
                }),
                "value.txt",
              ),
            ],
          },
        );
      }
      case "set": {
        for (const unverified of written.unverified) {
          warnings.report(
            `${args.name} was set, but what it now holds in the ${unverified.kind} kind could not be read: ${errorMessage(unverified.cause)}`,
          );
        }
        const unread = new Set(
          written.unverified.map((unverified) => {
            return unverified.kind;
          }),
        );
        const primary = unread.has("primary") ? UNKNOWN_STATE : stateOf(written.state.primary);
        const preview = unread.has("preview") ? UNKNOWN_STATE : stateOf(written.state.preview);
        const verdict = previewVerdict({
          environment: this.environment.name.value,
          fromDefault: this.environment.name.source === "default",
          ci: runsInCi(this.env),
          credentialSet: true,
          strict: false,
        });
        const applies =
          "The new preview value applies to the next preview: a preview build keeps using the variables its last deploy froze.";
        const hint =
          verdict === "unnamed-ci-build"
            ? "Name the environment with --env preview: a CI build that names none is not known to be a preview, and preview skips it."
            : "Run it in the preview or development environment: preview skips any other.";
        const previewActions = verdict === "preview" ? [applies] : [applies, hint];
        const actions = write.preview
          ? previewActions
          : [
              "The new value applies after the next deploy: sign-ins keep using the variables the last deploy froze.",
            ];
        const previewCommands =
          verdict === "preview"
            ? [
                this.suggest({
                  id: "preview",
                  flags: {
                    origin: ["<preview-url>"],
                    message: WHAT_CHANGED,
                  },
                }),
              ]
            : [];
        const commands = write.preview
          ? previewCommands
          : [
              this.suggest({
                id: "deploy",
                flags: { message: WHAT_CHANGED },
              }),
            ];

        const title = `Set ${escapeControlCharacters(args.name)} on the project`;

        return {
          status: "ok",
          data: {
            title,
            name: args.name,
            type: flags.as,
            kinds: write.kinds,
            primary,
            preview,
          },
          summary: {
            title,
            sections: [],
            lines: this.tabulateDetail(undefined, ["primary", "preview"], {
              primary: stateCell(primary),
              preview: stateCell(preview),
            }).split("\n"),
          },
          next: { actions, commands },
        };
      }
    }
  }

  /**
   * What `--secret` and `--preview` decide, once a run's own flags and
   * arguments have been judged: a dry run and a real one refuse the same input.
   * This is the one place a run reads `--secret` and `--preview` as a decision:
   * the write carries both, and owns which kinds they set, from here on.
   *
   * @param input.args - The arguments the command accepts.
   * @param input.flags - The flags the command accepts.
   * @returns The write this run makes.
   * @throws {ZitadelError} When the flags and arguments disagree.
   */
  private checked({
    args,
    flags,
  }: Pick<Admitted<typeof VariableSet>, "args" | "flags">): VariableWrite {
    const write = VariableWrite.of({
      secret: flags.secret,
      preview: flags.preview,
    });

    if (write.secret && flags.as !== "string") {
      throw refusalError(SECRET_AS_STRING_REFUSAL, {});
    }
    if (write.secret && args.value !== undefined) {
      throw refusalError(SECRET_VALUE_REFUSAL, {});
    }
    if (args.value !== undefined && !VariableView.parse(args.value, flags.as).ok) {
      throw refusalError(VALUE_TYPE_REFUSAL, {
        value: args.value,
        as: flags.as,
      });
    }

    return write;
  }
}
