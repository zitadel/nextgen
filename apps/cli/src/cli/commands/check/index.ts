import { Flags } from "@oclif/core";

import { CommandGroups } from "@/cli/commands/groups";
import { ChoosingServerCommand } from "@/cli/commands/server-command";
import { type Admitted, BaseCommand, type CommandResult, nonBlankString } from "@/cli/core";
import { filled, reads, type Refused } from "@/cli/core/flags";
import { type Refusal, refusalError } from "@/cli/core/refusal";
import { Telemetered } from "@/cli/telemetry/telemetered";
import { ZitadelError } from "@/lib/errors";
import {
  type Baseline,
  type CheckHost,
  type CheckResult,
  type CheckRun,
  type CheckStatus,
  Checks,
  ChecksError,
  type ListedCheck,
} from "@/lib/checks";
import { prose } from "@/lib/oclif/rendering";
import { Project } from "@/lib/project";
import { ZitadelRuntime } from "@/lib/server";
import { type SuggestedCommand, WHAT_CHANGED } from "@/lib/suggestion";
import { relatedFlags } from "@/lib/suggestion/relations";
import { escapeControlCharacters } from "@/lib/terminal-text";
import { warnings } from "@/lib/ui";

/** What a commit is named after in `--baseline`, as in `git:HEAD`. */
const COMMIT_PREFIX = "git:";

/**
 * What `--baseline` names: a commit, written `git:<ref>`, or a folder. It
 * refuses a blank value and a `git:` that no commit follows, which is what a
 * shell leaves of `git:$BASE` when the variable is unset: comparing with
 * something else then would pass a change the baseline it meant fails.
 */
const BASELINE = {
  schema: filled
    .refine((value) => {
      return value !== COMMIT_PREFIX;
    }, "git: names no commit")
    .transform((value): Baseline => {
      if (value.startsWith(COMMIT_PREFIX)) {
        return { commit: value.slice(COMMIT_PREFIX.length) };
      }
      return { folder: value };
    }),
  refusal: {
    message: "{input}: {problem}",
    hint: "Name a folder that holds the .zitadel/ folder from before the change, or a commit as git:<ref>, such as git:HEAD.",
    details: {
      flag: "{input}",
    },
  },
} as const satisfies Refused<Baseline>;

/** How a run is refused on a server that is not on this machine. */
const REMOTE_SERVER_REFUSAL = {
  message: "The checks run only on a server of this machine, and {server} is not one",
  hint: "The checks sign people up in a project of their own, which only a local server lets anyone create. Leave --server out and the checks start one for the run, or name a local server that is running.",
  next: ["{retry}"],
} as const satisfies Refusal;

/** How each check is marked on its line. */
const MARKS: Record<CheckStatus, string> = {
  passed: "✓",
  failed: "✗",
  unverified: "?",
  accepted: "~",
};

/** One check as `--json` reports it. */
type ReportedCheck = Readonly<{
  /** The check's stable name, which `--accept` takes. */
  id: string;
  /** What the check is about: new people, people from before the change, a promise, … */
  group: string;
  /** What the check shows, in a sentence. */
  title: string;
  /** What it came to. */
  status: CheckStatus;
  /** What happened, for someone who has to act on it; absent on a pass. */
  explanation: string | undefined;
  /** What to change so that it passes, where the checks know. */
  suggested_fix: string | undefined;
  /** Why it did not pass, in the words of the step or the server. */
  reason: string | undefined;
  /** What the person saw and did, step by step. */
  trail: readonly string[];
  /** What else is known about it, such as which claims arrived. */
  notes: readonly string[];
  /** What passed and a person would still trip over. */
  warnings: readonly string[];
}>;

/** One check as `--list` reports it under `--json`. */
type ReportedListing = Readonly<{
  /** The check's stable name, which `--accept` takes. */
  id: string;
  /** What the check is about: new people, people from before the change, a promise, … */
  group: string;
  /** What the check shows, in a sentence. */
  title: string;
  /** What must hold for it to pass, a sentence each. */
  asserts: readonly string[];
  /** What else there is to know: who the person is, when it runs, what it only warns about. */
  notes: readonly string[];
}>;

/** What a run says it walked, where that is not the login Zitadel serves. */
const WALKED = {
  app: "They walked your app's own pages in a browser.",
  calls:
    'They made the sign-in calls your app\'s server makes, and saw none of its pages. Name the app under "app" in .zitadel/checks.json to have those checked.',
} as const;

/** A run's checks as a terminal shows them, in the parts a rendering picks from. */
export type DrawnChecks = Readonly<{
  /** A line per check, and under one that did not pass what belongs to it. */
  checks: readonly string[];
  /** How many checks came to what, such as `8 passed, 1 failed`. */
  totals: string;
  /** Where the checks ran, and that the project was left alone. */
  where: string;
}>;

/**
 * `zitadel check`: whether people can still sign up and sign in under the
 * configuration in `.zitadel/`.
 *
 * @remarks
 * The checks are derived from the configuration and walk the login as the
 * people it has to work for, on a project the run creates for itself. With a
 * baseline, people sign up under the configuration from before the change
 * first, so the run shows whether they still get in. A check that does not
 * pass fails the command with `E_VALIDATION`, carrying every check.
 *
 * It takes `--server` and never asks for one: with none it starts a server of
 * its own and stops it again, so it runs in a pipeline and beside a local
 * server the developer already has running.
 */
export default class Check extends Telemetered(ChoosingServerCommand(BaseCommand)) {
  static override description =
    `Check that people can still sign up and sign in under your local configuration.

Reads .zitadel/, works out what its login has to let people do, and walks it as each of them: someone new, with a password and through each identity provider, and returning users by what they hold. That is the login Zitadel serves, or the sign-in calls your app's server makes when no login flow is stored, or your app's own pages in a browser when .zitadel/checks.json names an "app". With --baseline it also signs people up under the configuration from before the change, so you see whether they still get in. What .zitadel/checks.json promises is checked as well.

The checks run on a local server, in a project they create for themselves. Without --server they start a server for the run and stop it again. Nothing is deployed to your own project, and none of your files is changed. https://preview.zitadel.com/docs/guides/check-login-changes explains each result.

With --list nothing runs: it prints every check a run with the same flags would make, and what each one asserts, from the files alone.`;
  static override group = CommandGroups.signIn;
  static override groupOrder = 0;

  static override examples = [
    "<%= config.bin %> check",
    "<%= config.bin %> check --baseline git:HEAD",
    "<%= config.bin %> check --baseline git:main --revert",
    "<%= config.bin %> check --baseline ../before --accept existing:password",
    "<%= config.bin %> check --list --baseline git:HEAD",
  ];
  static override flags = relatedFlags(
    {
      baseline: Flags.custom<Baseline>({
        parse: reads(BASELINE),
      })({
        description:
          "The configuration from before the change: a folder that holds its .zitadel/ folder, or a commit as git:<ref>, such as git:HEAD for what is committed.",
      }),
      revert: Flags.boolean({
        description:
          "Also apply the baseline again after the change, and check that everyone still gets in on the way back.",
      }),
      accept: nonBlankString({
        multiple: true,
        description:
          "The id of a check that may fail or stay unverified, such as existing:password, for a change that means it; repeat it for several.",
      }),
      list: Flags.boolean({
        description:
          "List the checks a run with the same flags would make and what each one asserts, without running any. It reads the files only: no server is started or reached.",
      }),
    },
    { revert: { dependsOn: ["baseline"] }, list: { exclusive: ["accept"] } },
  );

  /**
   * Runs the checks and reports each one. When one does not pass, the checks
   * are the explanation: the hint shows them on a terminal, and under `--json`
   * they travel in the error's details.
   *
   * With `--list` nothing runs: the checks a run would make are listed, each
   * with what it asserts.
   *
   * @param input.flags - `--baseline`, `--revert`, `--accept` and `--list`.
   * @returns Every check, when all of them passed or were accepted.
   * @throws {@link ZitadelError} With `E_VALIDATION` when a check failed or
   *   could not be verified, or the checks could not start.
   */
  protected async execute({ flags }: Admitted<typeof Check>): Promise<CommandResult> {
    if (flags.list) {
      // A list reads files only, so it neither needs a server nor judges the one named.
      return this.listing(flags.baseline, flags.revert === true);
    }
    const server = await this.givenServer();
    if (server !== undefined) {
      // A server that was named is the run's from here on, so a refusal and a
      // run that fails on it name it too.
      this.meta = { ...this.meta, source: server };
      if (!ZitadelRuntime.fromUrl(server).isLoopback()) {
        throw refusalError(
          REMOTE_SERVER_REFUSAL,
          { server },
          { retry: await this.again("check", { without: ["server"] }) },
        );
      }
    }
    const run = await this.checks()
      .run({
        baseline: flags.baseline,
        revert: flags.revert,
        accept: flags.accept ?? [],
        server,
      })
      .catch(async (error: unknown) => {
        // The server the checks start has gone with its folder and its log, so
        // the way to see why it did not start is to run on one that stays.
        if (error instanceof ChecksError && error.reason === "checks-no-server") {
          throw error.given({ retry: await this.again("check", { with: { server: "local" } }) });
        }
        throw error;
      });
    this.meta = { ...this.meta, source: run.server };
    for (const warning of run.warnings) {
      warnings.report(warning);
    }

    const { report } = run;
    const { counts } = report;
    this.annotate({
      check_verdict: report.verdict,
      checks_total: report.results.length,
      checks_failed: counts.failed,
      checks_unverified: counts.unverified,
      checks_accepted: counts.accepted,
      baseline_source: sourceOfBaseline(flags.baseline),
      is_revert_checked: flags.revert === true,
      walked_login: report.login,
      is_throwaway_server: run.throwaway,
      is_listed: false,
    });

    const data = {
      verdict: report.verdict,
      login: report.login,
      counts,
      checks: report.results.map((check) => {
        return this.reported(check);
      }),
      accepted: report.accepted,
      baseline: flags.baseline ?? null,
      server: run.server,
      throwaway_server: run.throwaway,
      duration_ms: report.durationMs,
    };
    const drawn = this.renderChecks(run, this.meta.verbose);
    const pretty = [...drawn.checks, "", drawn.totals, "", drawn.where].join("\n");
    if (report.verdict !== "passed") {
      throw new ZitadelError("E_VALIDATION", this.shortfall(run), {
        details: data,
        hint: pretty,
      });
    }

    const accepted = counts.accepted === 0 ? "" : `, ${counts.accepted} accepted`;
    const title = `${this.counted(counts.passed)} passed${accepted}`;

    return {
      status: "ok",
      data: { title, ...data },
      pretty: prose(pretty),
      summary: {
        title,
        sections: [],
        // The title already counts the checks, so the totals stay out here.
        lines: escapeControlCharacters([...drawn.checks, "", drawn.where].join("\n")).split("\n"),
      },
      next: { commands: await this.nextAfterPass(flags.baseline) },
    };
  }

  /**
   * Lists the checks a run with the same flags would make, and what each one
   * asserts. Nothing runs: no server is started, and nothing is applied.
   *
   * @param baseline - What a run would compare with, if anything.
   * @param revert - Whether a run would also check the way back.
   * @returns Every check a run would make, in the order it makes them.
   * @throws {ChecksError} When the folder has no configuration, the baseline
   *   cannot be found, or a file of either cannot be read.
   */
  private async listing(baseline: Baseline | undefined, revert: boolean): Promise<CommandResult> {
    const checks = await this.checks().list({ baseline, revert });
    this.annotate({
      checks_total: checks.length,
      baseline_source: sourceOfBaseline(baseline),
      is_revert_checked: revert,
      is_listed: true,
    });
    const title = `${this.counted(checks.length)} listed`;
    const lines = checks.flatMap((check) => {
      return this.listedLines(check);
    });
    const where =
      "Nothing ran: the list is read from the files. A dash marks what a check asserts, and the lines under it say who the person is and when the check runs.";
    return {
      status: "ok",
      data: {
        title,
        checks: checks.map((check): ReportedListing => {
          return {
            id: check.id,
            group: check.group,
            title: check.title,
            asserts: check.asserts,
            notes: check.notes,
          };
        }),
        baseline: baseline ?? null,
        revert,
      },
      pretty: prose([...lines, title, "", where].join("\n")),
      summary: {
        title,
        sections: [],
        lines: escapeControlCharacters([...lines, where].join("\n")).split("\n"),
      },
      next: { commands: [await this.again("check", { without: ["list"] })] },
    };
  }

  /**
   * One listed check for a terminal.
   *
   * @param check - The check.
   * @returns Its title and id, what it asserts on a dash each, and under those
   *   what else there is to know, closed by a blank line.
   */
  private listedLines(check: ListedCheck): string[] {
    return [
      `${check.title} (${check.id})`,
      ...check.asserts.map((assert) => {
        return `  - ${assert}`;
      }),
      ...check.notes.map((note) => {
        return `    ${note}`;
      }),
      "",
    ];
  }

  /**
   * The checks of the folder the run is in, for this run.
   *
   * @returns The checks, ready to run or to list.
   */
  private checks(): Checks {
    return Checks.of(this.cwd, {
      cliVersion: this.config.version,
      env: this.env,
      signal: this.signal,
      progress: (message) => {
        this.info(message);
      },
      refused: (error) => {
        const worded = this.worded(error);
        return { message: worded.message, fix: worded.hint };
      },
      engine: this.engine(),
    });
  }

  /**
   * The engine that runs the checks. Production names none, so the checks run
   * the one the test kit runs too; a test overrides this to answer for it.
   *
   * @returns The engine, or nothing for the real one.
   */
  protected engine(): CheckHost["engine"] {
    return undefined;
  }

  /**
   * One check as `--json` reports it, in the wire's casing. What the walk
   * behind it came to stays out: it is what the checks judge a promise by, and
   * the judgement is already here.
   *
   * @param check - The check.
   * @returns What the envelope carries of it.
   */
  private reported(check: CheckResult): ReportedCheck {
    return {
      id: check.id,
      group: check.group,
      title: check.title,
      status: check.status,
      explanation: check.explanation,
      suggested_fix: check.suggestedFix,
      reason: check.reason,
      trail: check.trail,
      notes: check.notes,
      warnings: check.warnings,
    };
  }

  /**
   * The headline of a run that did not pass.
   *
   * @param run - The run.
   * @returns How many checks failed, or how many could not be verified when
   *   none failed, out of all of them.
   */
  private shortfall(run: CheckRun): string {
    const { counts, results } = run.report;
    const all = this.counted(results.length);
    if (counts.failed === 0) {
      return `${counts.unverified} of ${all} could not be verified`;
    }
    const unverified = counts.unverified === 0 ? "" : `, ${counts.unverified} not verified`;
    return `${counts.failed} of ${all} failed${unverified}`;
  }

  /**
   * A number of checks, in words.
   *
   * @param count - How many.
   * @returns `1 login check`, or `<count> login checks`.
   */
  private counted(count: number): string {
    return count === 1 ? "1 login check" : `${count} login checks`;
  }

  /**
   * What to run once every check passed: the same checks against what is
   * committed when the run compared with nothing, and the deploy when the
   * directory is a project that can be deployed.
   *
   * The deploy is aimed at the directory alone: a `--server` the checks ran on
   * is where they ran, not where the project lives.
   *
   * @param baseline - What the run compared with, if anything.
   * @returns The commands, most thorough first.
   */
  private async nextAfterPass(baseline: Baseline | undefined): Promise<SuggestedCommand[]> {
    const compared =
      baseline === undefined
        ? [await this.again("check", { with: { baseline: `${COMMIT_PREFIX}HEAD` } })]
        : [];
    if (!(await Project.at(this.folder).hasConfig())) {
      return compared;
    }
    const deploy = this.suggestWith({ cwd: this.scope().cwd })({
      id: "deploy",
      flags: { message: WHAT_CHANGED },
    });
    return [...compared, deploy];
  }

  /**
   * The checks for a terminal.
   *
   * @remarks
   * Protected rather than private so its unit test can reach it through a
   * subclass.
   *
   * @param run - The run.
   * @param verbose - Whether each check also shows what the person saw and
   *   did, and says in full what an earlier check already said.
   * @returns A line per check; under one that did not pass, what happened, how
   *   to fix it where the checks know, and the flag that goes ahead anyway;
   *   then the totals, and where the checks ran.
   */
  protected renderChecks(run: CheckRun, verbose: boolean): DrawnChecks {
    const { report } = run;
    const { counts } = report;
    const lines = report.results.flatMap((check) => {
      return this.checkLines(check, verbose, verbose ? undefined : this.saidBy(check, report));
    });
    const totals = [
      `${counts.passed} passed`,
      counts.failed === 0 ? undefined : `${counts.failed} failed`,
      counts.unverified === 0 ? undefined : `${counts.unverified} not verified`,
      counts.accepted === 0 ? undefined : `${counts.accepted} accepted`,
    ].filter((part) => {
      return part !== undefined;
    });
    const walked = report.login === "flow" ? "" : ` ${WALKED[report.login]}`;
    const where = run.throwaway
      ? `The checks ran on a local server started for them and stopped again. Your project was not touched.${walked}`
      : `The checks ran on ${run.server}, in a project of their own that stays there. Your project was not touched.${walked}`;
    return {
      // A check that did not pass ends on a blank line, which the last one
      // leaves to whatever follows the checks.
      checks: lines.at(-1) === "" ? lines.slice(0, -1) : lines,
      totals: totals.join(", "),
      where,
    };
  }

  /**
   * The earlier check that already says what this one would: one change often
   * stops several people at the same step, and reading its explanation and fix
   * once is enough.
   *
   * @param check - The check.
   * @param report - Every check of the run, in the order they are shown.
   * @returns The first check that came to the same, for the same reason and
   *   with the same fix, when that is not this one.
   */
  private saidBy(check: CheckResult, report: CheckRun["report"]): CheckResult | undefined {
    if (check.explanation === undefined) {
      return undefined;
    }
    const first = report.results.find((other) => {
      return (
        other.status === check.status &&
        other.explanation === check.explanation &&
        other.suggestedFix === check.suggestedFix
      );
    });
    return first === check ? undefined : first;
  }

  /**
   * The lines of one check.
   *
   * @param check - The check.
   * @param verbose - Whether to show what the person saw and did.
   * @param said - The earlier check whose explanation and fix are this one's
   *   too, when they are to be shown once.
   * @returns Its marked title and what belongs under it.
   */
  private checkLines(
    check: CheckResult,
    verbose: boolean,
    said: CheckResult | undefined,
  ): string[] {
    const head = `${MARKS[check.status]} ${check.title}`;
    const trail = verbose && check.trail.length > 0 ? [`  ${check.trail.join(" · ")}`] : [];
    const cautions = check.warnings.map((warning) => {
      return `  ! ${warning}`;
    });
    if (check.status === "passed") {
      const notes = verbose
        ? check.notes.map((note) => {
            return `  ${note}`;
          })
        : [];
      return [head, ...trail, ...notes, ...cautions];
    }
    if (check.status === "accepted") {
      return [
        head,
        ...trail,
        ...check.notes.map((note) => {
          return `  ${note}`;
        }),
        ...cautions,
      ];
    }
    const unverified = check.status === "unverified";
    // The server's refusal of a configuration, and an accept nothing needed,
    // are never accepted: there is nothing behind them to go ahead with.
    const acceptable = check.group !== "apply" && !check.id.startsWith("accept:");
    const goAhead = unverified
      ? `To go ahead without it, pass --accept ${check.id}`
      : `If the change means this, pass --accept ${check.id}`;
    const closing = [...(acceptable ? [`  ${goAhead}`] : []), ...cautions];
    if (said !== undefined) {
      const fix = check.suggestedFix === undefined ? "" : " The same fix applies.";
      const same = unverified
        ? `Not verified, for the same reason as "${said.title}" above.`
        : `For the same reason as "${said.title}" above.`;
      return [head, ...trail, "", `  ${same}${fix}`, ...closing, ""];
    }
    const happened = check.explanation ?? check.reason ?? "no reason given";
    const fix = check.suggestedFix === undefined ? [] : [`  Suggested fix: ${check.suggestedFix}`];
    return [
      head,
      ...trail,
      "",
      `  ${unverified ? "Not verified: " : ""}${happened}`,
      "",
      ...fix,
      ...closing,
      ...(fix.length === 0 && closing.length === 0 ? [] : [""]),
    ];
  }
}

/**
 * What a run compares the configuration with, as telemetry counts it.
 *
 * @param baseline - What `--baseline` named, if anything.
 * @returns `none`, `commit` or `folder`, never the commit or the folder itself.
 */
function sourceOfBaseline(baseline: Baseline | undefined): "none" | "commit" | "folder" {
  if (baseline === undefined) {
    return "none";
  }
  return "commit" in baseline ? "commit" : "folder";
}
