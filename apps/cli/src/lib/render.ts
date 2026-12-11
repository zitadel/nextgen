import type { ApplyResult } from "../commands/apply.ts";
import type { DiffResult } from "../commands/diff.ts";
import type { DoctorResult } from "../commands/doctor.ts";
import type { PullResult } from "../commands/pull.ts";
import type { ValidateResult } from "../commands/validate.ts";
import type { Difference } from "./compare.ts";
import { pathOf } from "./resources.ts";

const SIGN: Record<Difference["change"], string> = {
  add: "+",
  change: "~",
  remove: "-",
  same: " ",
  unknown: "?",
};

const SAYS: Record<Difference["change"], string> = {
  add: "added to the project",
  change: "changed on the project",
  remove: "removed from the project: no file holds it",
  same: "the same",
  unknown: "set again: the server cannot read it back to compare",
};

/** The differences as lines, the ones that change nothing left out. */
export function differenceLines(differences: readonly Difference[]): string[] {
  const lines: string[] = [];
  for (const difference of differences) {
    if (difference.change === "same") continue;
    const file = pathOf(difference.kind, difference.handle);
    lines.push(`${SIGN[difference.change]} ${file}  ${SAYS[difference.change]}`);
    for (const at of difference.paths ?? []) lines.push(`    ${at}`);
  }
  return lines;
}

function variableLines(variables: readonly string[]): string[] {
  if (variables.length === 0) return [];
  return [
    "",
    "Variables the config references. Each needs a value on every project (setVariables):",
    ...variables.map((name) => `  ${name}`),
  ];
}

export function renderPull(result: PullResult, where: string): string[] {
  const lines = [`Pulled version ${result.version} of ${where}.`];
  for (const file of result.written) lines.push(`  wrote    ${file}`);
  for (const file of result.deleted) lines.push(`  deleted  ${file}`);
  if (result.written.length === 0 && result.deleted.length === 0) {
    lines.push("The files already hold it.");
  }
  for (const kind of result.unreadable) {
    lines.push(`The project's ${kind} settings cannot be read back; their file is left as it is.`);
  }
  return [...lines, ...variableLines(result.variables)];
}

export function renderDiff(result: DiffResult, where: string): string[] {
  if (result.in_sync) return [`The files and ${where} hold the same login config.`];
  return [`Applying the files to ${where} would change:`, ...differenceLines(result.differences)];
}

export function renderApply(result: ApplyResult, where: string): string[] {
  const changes = differenceLines(result.differences);
  switch (result.outcome) {
    case "nothing":
      return [`Nothing to apply: ${where} already holds what the files hold.`];
    case "applied":
      return [`Applied to ${where}. Version ${result.version} is live.`, ...changes];
    case "unchanged": {
      const lines = [`Nothing changed: ${where} already holds what the files say.`];
      if (result.differences.some(({ change }) => change === "change")) {
        lines.push(
          "A file leaves out a setting the server fills in. Run `zitadel pull` to write it down:",
          ...changes,
        );
      }
      return lines;
    }
    case "dry_run":
      return [`A dry run. Applying to ${where} would change:`, ...changes];
    case "declined":
      return [`Not applied. ${where} is unchanged.`, ...changes];
  }
}

const MARK = { ok: "ok  ", warn: "warn", fail: "FAIL" } as const;

/** One line per environment: which project on which server. */
function environmentLines(result: DoctorResult): string[] {
  const known = result.environments.filter(({ url, project_id }) => url && project_id);
  if (known.length === 0) return [];
  return [
    "Environments",
    ...known.map((environment) => {
      const marks = [
        environment.local ? "this machine" : undefined,
        environment.claim === "unclaimed" && environment.claim_window_ends_at
          ? `unclaimed until ${environment.claim_window_ends_at.slice(0, 10)}`
          : environment.claim,
        environment.development ? "development" : undefined,
      ].filter((mark) => mark !== undefined);
      const project = environment.project_name
        ? `${environment.project_name} (${environment.project_id})`
        : environment.project_id;
      return `  ${environment.name ?? "default"}: ${project} on ${environment.url}${marks.length > 0 ? `  [${marks.join(", ")}]` : ""}`;
    }),
  ];
}

export function renderDoctor(result: DoctorResult): string[] {
  const lines: string[] = environmentLines(result);
  let section: string | null | undefined;
  for (const check of result.checks) {
    if (check.environment !== section) {
      section = check.environment;
      lines.push(...(lines.length > 0 ? [""] : []), section === null ? "Repository" : section);
    }
    lines.push(`  ${MARK[check.status]}  ${check.message}`);
    for (const detail of check.details ?? []) lines.push(`          ${detail}`);
    if (check.hint && check.status !== "ok") lines.push(`        ${check.hint}`);
  }
  const failed = result.checks.filter(({ status }) => status === "fail").length;
  const warned = result.checks.filter(({ status }) => status === "warn").length;
  lines.push(
    "",
    failed > 0
      ? `${failed} check${failed === 1 ? "" : "s"} failed.`
      : warned > 0
        ? `Nothing failed; ${warned} warning${warned === 1 ? "" : "s"}.`
        : "Everything is in order.",
  );
  return lines;
}

export function renderValidate(result: ValidateResult): string[] {
  return [
    `The ${result.resources} config file${result.resources === 1 ? "" : "s"} can be applied as far as a check without a server can tell.`,
    ...result.warnings.map((warning) => `warning: ${warning}`),
    ...variableLines(result.variables),
  ];
}
