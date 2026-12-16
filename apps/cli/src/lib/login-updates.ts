import { BackendError } from "@/lib/backend";
import { escapeControlCharacters } from "@/lib/terminal-text";

/** One thing that stops a Login from being updated, as the server names it. */
export interface LoginProblem {
  readonly resource?: string;
  readonly rule: string;
  readonly field?: string;
  readonly message?: string;
}

/** A Login a save left behind, as the save's answer lists it. */
export interface LoginToUpdate {
  readonly login: string;
  readonly link: string;
  readonly ready: boolean;
  readonly only?: readonly string[];
  readonly problems: readonly LoginProblem[];
}

/** What a failed Login request said, when the server named a reason. */
export interface LoginRefusal {
  readonly code: string;
  readonly message: string;
  readonly problems: readonly LoginProblem[];
  readonly version?: string;
}

/**
 * One line per problem, indented under whatever names the Login.
 *
 * @param problems - The problems the server listed.
 * @returns The lines, safe to print.
 */
export function problemLines(problems: readonly LoginProblem[]): string[] {
  return problems.map((problem) => {
    const where = problem.resource === undefined ? "" : `${problem.resource}: `;
    const what = problem.message ?? problem.field ?? "";

    return escapeControlCharacters(`    ${where}${what} (${problem.rule})`);
  });
}

/**
 * Reads the reason out of a failed Login request.
 *
 * @param error - What the request threw.
 * @returns The reason, undefined when the server gave none this reads.
 */
export function loginRefusal(error: unknown): LoginRefusal | undefined {
  if (!(error instanceof BackendError) || typeof error.body !== "object" || error.body === null) {
    return undefined;
  }
  const body = error.body as {
    code?: string;
    message?: string;
    details?: { details?: { failures?: readonly LoginProblem[]; version?: string } };
  };
  if (body.code === undefined || !/^(integrity|logins)\./.test(body.code)) {
    return undefined;
  }

  return {
    code: body.code,
    message: body.message ?? body.code,
    problems: body.details?.details?.failures ?? [],
    version: body.details?.details?.version,
  };
}
