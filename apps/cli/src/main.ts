import { createInterface } from "node:readline/promises";
import { parseArgs } from "node:util";

import { ApiError, apiErrorCode, apiErrorMessage, NetworkError } from "@zitadel/api/runtime/fetch";

import { apply } from "./commands/apply.ts";
import { diff } from "./commands/diff.ts";
import { doctor } from "./commands/doctor.ts";
import { pull } from "./commands/pull.ts";
import { validate } from "./commands/validate.ts";
import { connect } from "./lib/api.ts";
import { findWorkspace, readVariables, resolveTarget, type Target } from "./lib/environments.ts";
import { CliError } from "./lib/errors.ts";
import type { LoginConfigApi } from "./lib/live.ts";
import {
  differenceLines,
  renderApply,
  renderDiff,
  renderDoctor,
  renderPull,
  renderValidate,
} from "./lib/render.ts";

const HELP = `Moves a project's login config between files and the project.

Usage: zitadel <command> [options]

Commands:
  pull      Write the project's live login config into the files.
  diff      Show what applying the files would change on the project.
  apply     Make the project's login config equal to the files.
  validate  Check the files without a server.
  doctor    Check the setup: files, secrets, servers, variables. Changes nothing.

Options:
  -e, --env <name>     The environment in zitadel.json to talk to.
                       doctor checks every environment without it.
  -m, --message <text> apply: what the change does, recorded with its version.
      --dry-run        apply: show the change and write nothing.
  -y, --yes            apply: do not ask before writing.
      --exit-code      diff: exit with 2 when the files and the project differ.
      --json           Print one JSON object and nothing else.
  -h, --help           Show this help.
`;

/** What the process gives a run, so a test can give something else. */
export type Io = Readonly<{
  cwd: string;
  env: Readonly<Record<string, string | undefined>>;
  out: (line: string) => void;
  err: (line: string) => void;
  /** Whether a person is at the terminal to answer a question. */
  interactive: boolean;
  /** Opens the API of a project. Defaults to the real one. */
  connect?: (target: Target) => LoginConfigApi;
  /** Asks a yes/no question. Defaults to the terminal. */
  ask?: (question: string) => Promise<boolean>;
}>;

async function askTerminal(question: string): Promise<boolean> {
  const terminal = createInterface({ input: process.stdin, output: process.stderr });
  try {
    const answer = await terminal.question(`${question} [y/N] `);
    return /^y(es)?$/i.test(answer.trim());
  } finally {
    terminal.close();
  }
}

/**
 * What the server listed when it refused a change: every resource that failed
 * the checks of its kind (`rel.invalid`), or every field a malformed request
 * got wrong (`req.invalid`).
 */
function refusalDetails(body: unknown): string[] {
  const details = (
    body as { details?: { resources?: unknown; details?: { fields?: unknown } } } | null
  )?.details;
  const lines: string[] = [];
  if (Array.isArray(details?.resources)) {
    for (const entry of details.resources as {
      kind?: string;
      handle?: string;
      index?: number;
      message?: string;
      code?: string;
      details?: { details?: Record<string, unknown> };
    }[]) {
      const which = `${entry.kind ?? "resource"} ${entry.handle ?? `#${entry.index ?? 0}`}`;
      // What failed inside the resource, by JSON pointer, when the server says.
      const fields = entry.details?.details;
      if (typeof fields === "object" && fields !== null && Object.keys(fields).length > 0) {
        for (const [at, why] of Object.entries(fields)) {
          lines.push(`${which} ${at}: ${String(why)}`);
        }
      } else {
        lines.push(`${which}: ${entry.message ?? entry.code ?? "refused"}`);
      }
    }
  }
  if (Array.isArray(details?.details?.fields)) {
    for (const field of details.details.fields) lines.push(`field ${String(field)}`);
  }
  return lines;
}

/** What went wrong, in the one shape both outputs print. */
function explain(error: unknown): {
  code: string;
  message: string;
  hint?: string;
  details: readonly string[];
} {
  if (error instanceof CliError) {
    return { code: error.code, message: error.message, hint: error.hint, details: error.details };
  }
  if (error instanceof ApiError) {
    const code = apiErrorCode(error) ?? `http_${error.status}`;
    const hint =
      code === "rel.login_config_conflict"
        ? "Someone changed the login config in between. Run the command again."
        : code === "dep.variables_missing"
          ? "Run `zitadel doctor` to see which variables this project lacks, and give each a value (setVariables)."
          : error.status === 401 || error.status === 403
            ? "Check the project secret, and that it holds the login_config scopes."
            : undefined;
    return { code, message: apiErrorMessage(error), hint, details: refusalDetails(error.body) };
  }
  if (error instanceof NetworkError) {
    return { code: "unreachable", message: error.message, details: [] };
  }
  if (String((error as { code?: unknown } | null)?.code).startsWith("ERR_PARSE_ARGS")) {
    return {
      code: "usage",
      message: (error as Error).message.split(". ")[0] ?? "Invalid arguments",
      hint: "Run `zitadel --help`.",
      details: [],
    };
  }
  return {
    code: "unexpected",
    message: error instanceof Error ? error.message : String(error),
    details: [],
  };
}

/** Runs one command and answers the process's exit code. */
export async function main(argv: readonly string[], io: Io): Promise<number> {
  let json = argv.includes("--json");
  let command: string | undefined;
  try {
    const { values, positionals } = parseArgs({
      args: [...argv],
      allowPositionals: true,
      options: {
        env: { type: "string", short: "e" },
        message: { type: "string", short: "m" },
        "dry-run": { type: "boolean", default: false },
        yes: { type: "boolean", short: "y", default: false },
        "exit-code": { type: "boolean", default: false },
        json: { type: "boolean", default: false },
        help: { type: "boolean", short: "h", default: false },
      },
    });
    json = values.json;
    command = positionals[0];
    if (values.help) {
      io.out(json ? JSON.stringify({ ok: true, command: "help", usage: HELP }) : HELP);
      return 0;
    }
    if (command === undefined) {
      if (json) throw new CliError("usage", "No command given.", { hint: "Run `zitadel --help`." });
      io.out(HELP);
      return 1;
    }
    if (positionals.length > 1) {
      throw new CliError("usage", `Unexpected argument "${positionals[1]}".`, {
        hint: "Run `zitadel --help`.",
      });
    }

    const print = (result: object, lines: readonly string[], extra: object = {}): void => {
      if (json) io.out(JSON.stringify({ ok: true, command, ...extra, ...result }));
      else for (const line of lines) io.out(line);
    };

    const workspace = await findWorkspace(io.cwd);
    if (command === "validate") {
      const result = await validate(workspace.configDir);
      print(result, renderValidate(result));
      return 0;
    }
    if (command === "doctor") {
      const result = await doctor({
        workspace,
        variables: await readVariables(workspace.root, io.env),
        environment: values.env,
        connect: io.connect ?? connect,
        explain,
      });
      if (json) io.out(JSON.stringify({ ok: result.healthy, command, ...result }));
      else for (const line of renderDoctor(result)) io.out(line);
      return result.healthy ? 0 : 1;
    }
    if (command !== "pull" && command !== "diff" && command !== "apply") {
      throw new CliError("usage", `There is no command "${command}".`, {
        hint: "Run `zitadel --help`.",
      });
    }

    const variables = await readVariables(workspace.root, io.env);
    const target = resolveTarget(workspace, values.env, variables);
    const api = (io.connect ?? connect)(target);
    const where = target.environment
      ? `${target.environment} (${target.projectId})`
      : target.projectId;
    const about = { environment: target.environment ?? null, project_id: target.projectId };

    if (command === "pull") {
      const result = await pull(api, workspace.configDir);
      print(result, renderPull(result, where), about);
      return 0;
    }
    if (command === "diff") {
      const result = await diff(api, workspace.configDir);
      print(result, renderDiff(result, where), about);
      return values["exit-code"] && !result.in_sync ? 2 : 0;
    }

    const dryRun = values["dry-run"];
    const result = await apply(api, workspace.configDir, {
      message: values.message ?? "zitadel apply",
      dryRun,
      // A person at the terminal sees the change and agrees to it. Anything
      // else, such as an agent or a build step, ran the command to apply.
      confirm: async (differences) => {
        if (values.yes || json || !io.interactive) return true;
        io.err(`Applying the files to ${where} would change:`);
        for (const line of differenceLines(differences)) io.err(line);
        return (io.ask ?? askTerminal)("Apply?");
      },
    });
    print(result, renderApply(result, where), { ...about, dry_run: dryRun });
    return result.outcome === "declined" ? 1 : 0;
  } catch (error) {
    const failure = explain(error);
    if (json) {
      io.out(JSON.stringify({ ok: false, command: command ?? null, error: failure }));
    } else {
      io.err(`Error: ${failure.message}`);
      for (const detail of failure.details) io.err(`  ${detail}`);
      if (failure.hint) io.err(failure.hint);
    }
    return 1;
  }
}
