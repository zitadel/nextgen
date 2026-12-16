import type { ProviderSelection } from "@zitadel/config/idp";

import { type ZitadelErrorCode, ZitadelLibError } from "@/lib/lib-error";
import type { FlowIssue, FlowMethodUse } from "@/lib/zitadel/rules/types";
import type { UserSchema } from "@/lib/zitadel/resources/schemas/schema";
import type { ToggleableMethod } from "@/lib/zitadel/resources/schemas/types";
import type { JsonObject } from "@/lib/zitadel/types";

/**
 * Why a configuration failed, as the CLI words it. Each reason has one wording
 * in `src/cli/core/advice.ts`, so a new one cannot be added
 * without it.
 */
export type ConfigReason =
  | "bundle-too-large"
  | "client-id-mismatch"
  | "connection-exists"
  | "directory-in-the-way"
  | "duplicate-connection-slug"
  | "duplicate-connection-file"
  | "duplicate-handle"
  | "external-schema"
  | "file-blocked"
  | "file-exists"
  | "file-unreadable"
  | "flows-broken"
  | "flows-unchecked"
  | "invalid-handle"
  | "json-not-object"
  | "passkey-in-use"
  | "password-in-use"
  | "no-flow-for-schema"
  | "no-provider"
  | "no-sign-in-left"
  | "nothing-to-deploy"
  | "not-oidc-connection"
  | "outside-config"
  | "password-needs-identifier"
  | "password-policy-invalid"
  | "reference-alias"
  | "reference-outside-project"
  | "reference-secret"
  | "reference-unreadable"
  | "schema-ambiguous"
  | "schema-not-found"
  | "second-descriptor"
  | "shared-credentials"
  | "shared-variable"
  | "signup-policy-invalid"
  | "slug-taken"
  | "slug-taken-by-catalog-file"
  | "slug-taken-by-file"
  | "slug-taken-elsewhere"
  | "sso-action-collision"
  | "sso-lossy-rename"
  | "sso-rename-to-action"
  | "uneditable-region"
  | "unusable-setting"
  | "broken-files";

/**
 * What a configuration failure carries beyond its message.
 */
export type ConfigErrorOptions = {
  /**
   * Why it failed.
   */
  readonly reason: ConfigReason;

  /**
   * Structured facts about the failure, for a `--json` reader.
   */
  readonly details?: JsonObject | undefined;

  /**
   * Facts only the CLI's wording reads; a report does not show them.
   */
  readonly advice?: Record<string, unknown> | undefined;
};

/**
 * Anything `lib/zitadel` fails with.
 *
 * @remarks
 * A caller catches this, or one of its subclasses; the CLI turns it into its
 * own error in one place. It says what failed and why; what to do about it is
 * the CLI's, by `reason`.
 */
export class ConfigError extends ZitadelLibError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "ConfigError";

  /**
   * Why it failed.
   */
  override readonly reason: ConfigReason;

  /**
   * Structured facts about the failure, for a `--json` reader.
   */
  private readonly facts: JsonObject | undefined;

  /**
   * Facts only the CLI's wording reads.
   */
  private readonly forAdvice: Record<string, unknown> | undefined;

  /**
   * Make a configuration failure.
   *
   * @param message - What went wrong.
   * @param options - Why it failed, and the facts behind it.
   */
  constructor(message: string, options: ConfigErrorOptions) {
    super(message);
    this.reason = options.reason;
    this.facts = options.details;
    this.forAdvice = options.advice;
  }

  /**
   * The error code it is reported with.
   *
   * @remarks
   * A file or directory the OS refused to read carries its errno in
   * `details.code`; a permission failure is `E_AUTH`, as it is for any other
   * file the CLI reads.
   *
   * @returns The code.
   */
  override get code(): ZitadelErrorCode {
    const errno = this.facts?.code;
    if (errno === "EACCES" || errno === "EPERM") {
      return "E_AUTH";
    }
    if (this instanceof ConflictError) {
      return "E_CONFLICT";
    }
    if (this instanceof NotFoundError) {
      return "E_NOT_FOUND";
    }

    return "E_VALIDATION";
  }

  /**
   * The facts a `--json` reader gets, as the failure was made with them.
   *
   * @returns The facts, none when it was made with none.
   */
  override get details(): Readonly<Record<string, unknown>> {
    return this.facts ?? {};
  }

  /**
   * The facts the CLI's wording reads and a report does not show.
   *
   * @returns The facts, none when it was made with none.
   */
  override get adviceFacts(): Readonly<Record<string, unknown>> {
    return this.forAdvice ?? {};
  }
}

/**
 * One file that could not be taken as configuration, and why.
 */
export type FileProblem = {
  /**
   * The file's project-relative path.
   */
  readonly path: string;

  /**
   * What is wrong with it.
   */
  readonly problem: string;
};

/**
 * Files that are not what their kind of file must be, such as a connection
 * missing its `protocol`.
 *
 * @remarks
 * Every broken file is named at once, so one run lists everything to fix.
 */
export class BrokenFilesError extends ConfigError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "BrokenFilesError";

  /**
   * Every broken file, and what is wrong with each.
   */
  readonly problems: readonly FileProblem[];

  /**
   * Make the failure for these files.
   *
   * @param problems - Every broken file, and what is wrong with each.
   */
  constructor(problems: readonly FileProblem[]) {
    const paths = new Set(
      problems.map((entry) => {
        return entry.path;
      }),
    );
    const lines = problems.map((entry) => {
      return `  - ${entry.path}: ${entry.problem}`;
    });
    super(
      [
        `${paths.size} configuration ${new Intl.PluralRules("en").select(paths.size) === "one" ? "file is" : "files are"} not valid:`,
        ...lines,
      ].join("\n"),
      {
        reason: "broken-files",
        details: { problems },
      },
    );
    this.problems = problems;
  }
}

/**
 * An edit that cannot be made without discarding something written by hand.
 */
export class RefusedEditError extends ConfigError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "RefusedEditError";
}

/**
 * A handle that cannot name a file: the server supplied it, and a file named
 * after it would land outside its kind's directory or be one `read` never loads.
 */
export class InvalidHandleError extends ConfigError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "InvalidHandleError";

  /**
   * Refuse a handle that is not a single safe path segment.
   *
   * @param handle - The handle as the server gave it.
   */
  constructor(handle: string) {
    super(`${JSON.stringify(handle)} cannot be the name of a file`, {
      reason: "invalid-handle",
      details: { handle },
    });
  }
}

/**
 * Two things the configuration cannot hold at once, such as two connections
 * with one slug, or a new connection whose file name another one already has.
 */
export class ConflictError extends ConfigError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "ConflictError";
}

/**
 * Something the run named that the configuration does not have.
 */
export class NotFoundError extends ConfigError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "NotFoundError";
}

/**
 * The names of some schemas, for a failure's details.
 *
 * @param schemas - The schemas.
 * @returns Each one's name, in order.
 */
function namesOf(schemas: readonly UserSchema[]): readonly string[] {
  return schemas.map((schema) => {
    return schema.name;
  });
}

/**
 * A user schema asked for by a name no schema has, or asked for in a
 * configuration that has none.
 */
export class SchemaNotFoundError extends NotFoundError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "SchemaNotFoundError";

  /**
   * The name asked for, without a `.json` suffix, or `undefined` when none
   * was.
   */
  readonly requested: string | undefined;

  /**
   * Every schema the configuration has; none when it has no schema at all.
   */
  readonly known: readonly UserSchema[];

  /**
   * Make the failure for this name.
   *
   * @param requested - The name asked for, if any.
   * @param known - Every schema the configuration has.
   */
  constructor(requested: string | undefined, known: readonly UserSchema[]) {
    const unnamed = requested === undefined || known.length === 0;
    const message = unnamed
      ? "There is no user schema under .zitadel/schemas"
      : `No user schema is named ${requested}`;
    super(message, {
      reason: "schema-not-found",
      details: {
        requested: requested ?? null,
        known: namesOf(known),
      },
    });
    this.requested = requested;
    this.known = known;
  }
}

/**
 * A user schema asked for in a way more than one schema fits: by a name that
 * is one schema's file name and another's `objectType`, or by no name where
 * there are several.
 *
 * @remarks
 * Refused rather than guessed, since editing the wrong schema is worse than
 * asking which was meant.
 */
export class AmbiguousSchemaError extends ConfigError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "AmbiguousSchemaError";

  /**
   * The name asked for, without a `.json` suffix, or `undefined` when none
   * was.
   */
  readonly requested: string | undefined;

  /**
   * Every schema that fits.
   */
  readonly candidates: readonly UserSchema[];

  /**
   * Make the failure for these schemas.
   *
   * @param requested - The name asked for, if any.
   * @param candidates - Every schema that fits.
   */
  constructor(requested: string | undefined, candidates: readonly UserSchema[]) {
    const message =
      requested === undefined
        ? "There is more than one user schema, and none was named"
        : `More than one user schema is named ${requested}`;
    super(message, {
      reason: "schema-ambiguous",
      details: {
        requested: requested ?? null,
        candidates: namesOf(candidates),
      },
    });
    this.requested = requested;
    this.candidates = candidates;
  }
}

/**
 * The user schema a change would leave with no way to sign in.
 */
export type NoSignInLeft = {
  /**
   * The schema's file.
   */
  readonly path: string;

  /**
   * The schema's name.
   */
  readonly schema: string;

  /**
   * What is being turned off: a method, or a provider.
   */
  readonly disabling: string;

  /**
   * The methods the schema enables before the change.
   */
  readonly usable: readonly string[];

  /**
   * The methods the schema could enable instead.
   */
  readonly alternatives: readonly string[];
};

/**
 * A change that turns off the last way to sign in to a user schema.
 *
 * @remarks
 * The server allows it, for a schema whose users are only managed through the
 * API, so the change is made only when the caller asks for it again with
 * `force`. It implements {@link NoSignInLeft}, so its fields cannot drift from
 * what it is made from.
 */
export class NoSignInLeftError extends ConfigError implements NoSignInLeft {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "NoSignInLeftError";

  /**
   * The schema's file.
   */
  readonly path: string;

  /**
   * The schema's name.
   */
  readonly schema: string;

  /**
   * What is being turned off: a method, or a provider.
   */
  readonly disabling: string;

  /**
   * The methods the schema enables before the change.
   */
  readonly usable: readonly string[];

  /**
   * The methods the schema could enable instead.
   */
  readonly alternatives: readonly string[];

  /**
   * Make the failure for this schema.
   *
   * @param input - The schema, what is being turned off, and what it has left.
   */
  constructor(input: NoSignInLeft) {
    super(`${input.path} would have no way to sign in left`, {
      reason: "no-sign-in-left",
      details: { file: input.path, usable: input.usable, alternatives: input.alternatives },
    });
    this.path = input.path;
    this.schema = input.schema;
    this.disabling = input.disabling;
    this.usable = input.usable;
    this.alternatives = input.alternatives;
  }
}

/**
 * A new file that would replace one already there.
 *
 * @remarks
 * Raised by every store alike, so a caller that scaffolds can say what to do
 * whichever store it has. The hint names no flag, as not every command that
 * writes a new file has `--force`; a caller that does replace files words
 * its own.
 */
export class FileExistsError extends ConflictError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "FileExistsError";

  /**
   * The project-relative path that is already taken.
   */
  readonly path: string;

  /**
   * Make the failure for this path.
   *
   * @param path - The project-relative path that is already taken.
   */
  constructor(path: string) {
    super(`${path} already exists`, {
      reason: "file-exists",
      details: { file: path },
    });
    this.path = path;
  }
}

/**
 * A provider a new project was to offer that already has a connection, which
 * a scaffold never replaces.
 *
 * @remarks
 * A connection may hold a client id someone registered with the vendor and a
 * slug the schemas and flows already name, so the file is the developer's,
 * with or without `force`. The provider is kept, so the caller can say how to
 * enable it with the connection that is there.
 */
export class ConnectionExistsError extends ConflictError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "ConnectionExistsError";

  /**
   * The project-relative path of the connection already there.
   */
  readonly path: string;

  /**
   * The provider, as it was chosen.
   */
  readonly selection: ProviderSelection;

  /**
   * Make the failure for this connection.
   *
   * @param path - The project-relative path of the connection already there.
   * @param selection - The provider, as it was chosen.
   */
  constructor(path: string, selection: ProviderSelection) {
    super(`${path} already exists`, {
      reason: "connection-exists",
      details: { file: path },
    });
    this.path = path;
    this.selection = selection;
  }
}

/**
 * A connection that holds its client id as a value, given another one.
 *
 * @remarks
 * Reusing the connection would keep the id it holds, so the one given would
 * silently not apply. A connection that references a variable holds no id to
 * disagree with.
 */
export class ClientIdMismatchError extends ConfigError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "ClientIdMismatchError";

  /**
   * The project-relative path of the connection.
   */
  readonly path: string;

  /**
   * Make the failure for this connection.
   *
   * @param path - The project-relative path of the connection.
   * @param stored - The client id the connection holds.
   * @param supplied - The client id the developer gave.
   */
  constructor(path: string, stored: string, supplied: string) {
    super(`${path} already uses client id ${stored}, not ${supplied}`, {
      reason: "client-id-mismatch",
      details: {
        file: path,
        stored_client_id: stored,
        supplied_client_id: supplied,
      },
    });
    this.path = path;
  }
}

/**
 * A connection with a slug wanted for an OIDC connection that has no issuer,
 * so it is not an OIDC connection to reuse at all.
 */
export class NotOidcConnectionError extends ConflictError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "NotOidcConnectionError";

  /**
   * The project-relative path of the connection.
   */
  readonly path: string;

  /**
   * Make the failure for this connection.
   *
   * @param path - The project-relative path of the connection.
   * @param slug - Its slug.
   */
  constructor(path: string, slug: string) {
    super(`${path} is already named ${slug} and is not an OIDC connection`, {
      reason: "not-oidc-connection",
      details: { file: path, slug },
    });
    this.path = path;
  }
}

/**
 * A setting a connection holds that the platform would not take as typed,
 * such as a blank display name.
 */
export class UnusableSettingError extends ConfigError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "UnusableSettingError";

  /**
   * The project-relative path of the connection.
   */
  readonly path: string;

  /**
   * Make the failure for this setting.
   *
   * @param path - The project-relative path of the connection.
   * @param slug - Its slug.
   * @param what - How the message names the setting, such as "a display name".
   * @param problem - What the platform's parser found wrong with it.
   */
  constructor(path: string, slug: string, what: string, problem: string) {
    super(`${path} holds ${what} that cannot be used: ${problem}`, {
      reason: "unusable-setting",
      details: { file: path, slug },
    });
    this.path = path;
  }
}

/**
 * What every {@link BrokenFlows} report carries.
 */
type BrokenFlowsBase = {
  /**
   * The user schema the change edits.
   */
  readonly file: string;

  /**
   * The line the listed issues follow.
   */
  readonly heading: string;

  /**
   * Every issue, as the server's flow rules word it.
   */
  readonly issues: readonly FlowIssue[];
};

/**
 * What a {@link BrokenFlowsError} reports: issues a change brings or a flow
 * already has, or a method being disabled that steps still use.
 */
export type BrokenFlows =
  | (BrokenFlowsBase & {
      readonly kind: "broken";

      /**
       * Set when the flows could not be checked at all, because one already
       * fails, so the issues are those flows' own and not the change's.
       */
      readonly unchecked?: true;
    })
  | (BrokenFlowsBase & {
      readonly kind: "method-in-use";

      /**
       * The method being disabled.
       */
      readonly method: ToggleableMethod;

      /**
       * The steps that use the method being disabled.
       *
       * @remarks
       * Each is listed in place of the issues on it; any other issue is listed
       * as the server's rules word it.
       */
      readonly uses: readonly FlowMethodUse[];
    });

/**
 * A change a login flow would no longer validate after, or one that cannot be
 * judged because a flow already fails.
 *
 * @remarks
 * Its details name each issue and, for a method being disabled, each step that
 * still uses it.
 */
export class BrokenFlowsError extends ConfigError {
  /**
   * The class's name, which a log or a stack trace shows.
   */
  override readonly name: string = "BrokenFlowsError";

  /**
   * The method being disabled, when the failure is a step still using it.
   */
  readonly method: ToggleableMethod | undefined;

  /**
   * The steps that use the method being disabled; none for a report of issues
   * alone.
   */
  readonly uses: readonly FlowMethodUse[];

  /**
   * Make the failure for these issues.
   *
   * @param input - The schema, the heading, the issues, and the steps
   *   that use a method being disabled.
   */
  constructor(input: BrokenFlows) {
    const uses = BrokenFlowsError.usesOf(input);
    const unexplained = input.issues.filter((item) => {
      return !uses.some((use) => {
        return use.path === item.path && use.step === item.issue.step;
      });
    });
    const unexplainedLines = unexplained.map((item) => {
      return `${item.path}: ${item.issue.message}`;
    });
    const lines = [...uses.map(BrokenFlowsError.useLine), ...unexplainedLines];
    const listed = lines.map((line) => {
      return `  - ${line}`;
    });
    const issues = input.issues.map((item): JsonObject => {
      const issue = item.issue;
      if (issue.step === undefined) {
        return { path: item.path, rule: issue.rule, message: issue.message };
      }
      return { path: item.path, rule: issue.rule, message: issue.message, step: issue.step };
    });
    super([input.heading, ...listed].join("\n"), {
      reason: BrokenFlowsError.reasonOf(input),
      details: BrokenFlowsError.detailsOf(input, issues),
    });
    this.method = input.kind === "method-in-use" ? input.method : undefined;
    this.uses = uses;
  }

  /**
   * Why a report is a failure to judge, a failure it brings, or a method in
   * use.
   *
   * @param input - The report.
   * @returns The reason.
   */
  private static reasonOf(input: BrokenFlows): ConfigReason {
    if (input.kind === "method-in-use") {
      return input.method === "password" ? "password-in-use" : "passkey-in-use";
    }
    return input.unchecked === true ? "flows-unchecked" : "flows-broken";
  }

  /**
   * The steps a report says use a method being disabled.
   *
   * @param input - The report.
   * @returns The steps; none for a report of issues alone.
   */
  private static usesOf(input: BrokenFlows): readonly FlowMethodUse[] {
    if (input.kind === "broken") {
      return [];
    }
    return input.uses;
  }

  /**
   * The details a report carries for a `--json` reader.
   *
   * @param input - The report.
   * @param issues - Its issues, as the details list them.
   * @returns The schema and the issues, and for a method in use, each step.
   */
  private static detailsOf(input: BrokenFlows, issues: readonly JsonObject[]): JsonObject {
    if (input.kind === "broken") {
      return { file: input.file, issues };
    }
    const steps = input.uses.map((use): JsonObject => {
      const targetedBy = use.targetedBy.map((item): JsonObject => {
        if (item.purpose === undefined) {
          return { step: item.step, transition: item.transition };
        }
        return { step: item.step, transition: item.transition, purpose: item.purpose };
      });
      return {
        path: use.path,
        step: use.step,
        keeps: use.keeps,
        entry_for: use.entryFor,
        targeted_by: targetedBy,
      };
    });
    return { file: input.file, issues, steps };
  }

  /**
   * How a step that uses a method being disabled is listed.
   *
   * @remarks
   * Only a step left with nothing says what starts on it and leads to it, since
   * it is the one to go.
   *
   * @param use - The step.
   * @returns Its line.
   */
  private static useLine(use: FlowMethodUse): string {
    const at = `${use.path}: step ${JSON.stringify(use.step)} ${use.uses}`;
    if (use.keeps.length > 0) {
      return `${at}\n    Still has ${use.keeps.join(", ")}.`;
    }
    const purposes = use.entryFor.map((purpose) => {
      return `purposes.${purpose}`;
    });
    const transitions = use.staying.map((item) => {
      if (item.purpose === undefined) {
        return `${item.step}.${item.transition}`;
      }
      return `${item.step}.${item.transition} (via purposes.${item.purpose})`;
    });
    const entry = `Entry step of ${purposes.join(", ")}.`;
    const targeted = `Targeted by ${transitions.join(", ")}.`;
    const entryNotes = purposes.length > 0 ? [entry] : [];
    const targetedNotes = transitions.length > 0 ? [targeted] : [];
    const notes = ["Left with no field or sign-in method.", ...entryNotes, ...targetedNotes];
    return [at, notes.join(" ")].join("\n    ");
  }
}
