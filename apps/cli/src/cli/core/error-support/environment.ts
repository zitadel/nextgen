import { SERVER } from "@/constants";
import type { EnvironmentError, EnvironmentReason } from "@/lib/environment";

import type { Advice, Wordings } from "./wording";

/**
 * A fact that is text, or nothing.
 *
 * @param value - The fact as the error carries it.
 * @returns The text, or `undefined` when the fact is not text.
 */
function textOf(value: unknown): string | undefined {
  return typeof value === "string" ? value : undefined;
}

/**
 * The sources a run looked in, in order, as the hint names them.
 *
 * @param error - The failure.
 * @returns The sentence that lists the sources.
 */
function consultedIn(error: EnvironmentError): string {
  const sources = error.details.consulted;
  const names = Array.isArray(sources) ? sources.join(", ") : "";

  return `Consulted, in order: ${names}.`;
}

/**
 * The advice for a value the environment cannot run without.
 *
 * @remarks
 * The file to set the value in is the `--env-file` a run named, else the
 * environment's own `.env.<name>.local` when it is bound to a project. Only a
 * development environment with no project at all is pointed at `project create`,
 * run in the directory the run addressed, which need not be the shell's:
 * creating a project where the process environment already names one would
 * pair it with another's credential.
 *
 * @param error - The failure.
 * @returns The hint, and the command to run next when there is one.
 */
function missingVariable(error: EnvironmentError): Advice {
  const facts = { ...error.details, ...error.adviceFacts };
  const environment = textOf(facts.environment) ?? "";
  const variable = textOf(facts.variable) ?? "";
  const boundFile = textOf(facts.bound_file) ?? "";
  const envFile = textOf(facts.env_file);
  const file = envFile ?? (facts.bound === true ? boundFile : undefined);
  const consulted = consultedIn(error);
  if (file === undefined && facts.has_project_id !== true) {
    const cwd = textOf(facts.cwd);
    const elsewhere = cwd === undefined || cwd === process.cwd() ? {} : { cwd };
    const creating = environment === "development";

    return {
      hint: `${consulted} Set ${variable} in ${boundFile} or the process environment${creating ? ", or create the project" : ""}.`,
      next: creating ? [{ id: "project:create", flags: { origin: "<url>", ...elsewhere } }] : [],
    };
  }

  return {
    hint: `${consulted} Set ${variable} in ${file ?? boundFile} or the process environment.`,
  };
}

/**
 * What the CLI says of each reason an environment fails, one wording each.
 */
export const ENVIRONMENT_WORDINGS = {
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
  "environment-variable-missing": missingVariable,
} as const satisfies Wordings<EnvironmentReason, EnvironmentError>;
