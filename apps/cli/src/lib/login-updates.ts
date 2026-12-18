import { BackendError } from "@/lib/backend";
import { escapeControlCharacters } from "@/lib/terminal-text";

/** One reason an update of a Login would fail, as the server names it. */
export interface LoginReason {
  readonly resource?: string;
  readonly rule: string;
  readonly field?: string;
  readonly message?: string;
}

/** Whether an update of a Login would succeed, as the server says it. */
export type LoginUpdateOutcome = "would_succeed" | "would_fail";

/** A Login that has not taken a saved change yet, as the save's answer lists it. */
export interface LoginToUpdate {
  readonly login: string;
  readonly link: string;
  readonly update: LoginUpdateOutcome;
  readonly only_would_succeed?: readonly string[];
  readonly reasons?: readonly LoginReason[];
}

/** What a failed Login request said, when the server named a reason. */
export interface LoginRefusal {
  readonly code: string;
  readonly message: string;
  readonly reasons: readonly LoginReason[];
  readonly version?: string;
}

/** The sentence of each rule that has one; any other rule is said in the server's words. */
const SENTENCES: Readonly<Record<string, (name: string, field: string) => string>> = {
  required_field_not_collected: (name, field) => {
    return `${name} does not collect the required field ${field}`;
  },
  unknown_field: (name, field) => {
    return `${name} uses the field ${field}, which the schema does not have`;
  },
  second_factor_missing: (name) => {
    return `${name} has no second factor step, and the policy requires one`;
  },
};

/**
 * One reason as one plain sentence.
 *
 * @param reason - The reason the server listed.
 * @returns The sentence, safe to print.
 */
function reasonSentence(reason: LoginReason): string {
  const name = reason.resource?.split("/").pop() ?? "";
  const sentence = SENTENCES[reason.rule];
  const needsField = reason.rule !== "second_factor_missing";
  if (sentence === undefined || name === "" || (needsField && reason.field === undefined)) {
    return escapeControlCharacters(reason.message ?? reason.rule);
  }

  return escapeControlCharacters(sentence(name, reason.field ?? ""));
}

/**
 * One line per reason, indented under whatever names the Login.
 *
 * @param reasons - The reasons the server listed.
 * @param indent - The spaces before each line.
 * @returns The lines, safe to print.
 */
export function reasonLines(reasons: readonly LoginReason[] | undefined, indent = 2): string[] {
  return (reasons ?? []).map((reason) => {
    return `${" ".repeat(indent)}${reasonSentence(reason)}`;
  });
}

/**
 * Where a Login stands against what was saved since its last update.
 *
 * @param login - The Login, as the server returns it.
 * @returns Its line, and under it the reasons an update would fail.
 */
export function loginStandingLines(login: {
  readonly slug: string;
  readonly version: string;
  readonly updates: readonly unknown[];
  readonly update: LoginUpdateOutcome;
  readonly reasons?: readonly LoginReason[];
}): string[] {
  const slug = escapeControlCharacters(login.slug);
  if (login.version !== "" && login.updates.length === 0) {
    return [`${slug}: up to date.`];
  }
  const count = login.updates.length;
  const behind =
    login.version === ""
      ? "never updated"
      : `${count} ${count === 1 ? "change" : "changes"} since its last update`;
  if (login.update === "would_succeed") {
    return [`${slug}: ${behind}. An update would succeed.`];
  }

  return [`${slug}: ${behind}. An update would fail:`, ...reasonLines(login.reasons)];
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
    details?: { details?: { reasons?: readonly LoginReason[]; version?: string } };
  };
  if (body.code === undefined || !/^(integrity|logins)\./.test(body.code)) {
    return undefined;
  }

  return {
    code: body.code,
    message: body.message ?? body.code,
    reasons: body.details?.details?.reasons ?? [],
    version: body.details?.details?.version,
  };
}
