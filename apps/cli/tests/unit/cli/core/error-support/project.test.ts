import { describe, expect, it } from "vitest";

import { PROJECT_WORDINGS } from "@/cli/core/error-support/project";
import { ProjectError, type ProjectReason } from "@/lib/project";

/**
 * A failure of one reason, made the way the library makes it.
 *
 * @param reason - The reason.
 * @param details - The facts the library states with it.
 * @returns The failure.
 */
function failure(reason: ProjectReason, details?: Record<string, unknown>): ProjectError {
  return new ProjectError(`failed: ${reason}`, { code: "E_VALIDATION", reason, details });
}

const rows = [
  {
    reason: "project-config-missing",
    error: failure("project-config-missing"),
    hint: "Create the project first.",
    next: [{ id: "project:create", flags: { origin: "<url>" } }],
  },
  {
    reason: "project-env-line-break",
    error: failure("project-env-line-break", { key: "ZITADEL_PROJECT_SECRET" }),
    hint: "A .env value is a single line; remove the newline or store the value another way.",
    next: undefined,
  },
  {
    reason: "project-env-unquotable",
    error: failure("project-env-unquotable", { key: "ZITADEL_PROJECT_SECRET" }),
    hint: "Set it in the process environment instead of a .env file.",
    next: undefined,
  },
  {
    reason: "project-secret-missing",
    error: failure("project-secret-missing"),
    hint: "Run `zitadel doctor --fix` to restore the project secret from .env.development.local.",
    next: [{ id: "doctor", flags: { fix: true } }],
  },
  {
    reason: "project-server-mismatch",
    error: failure("project-server-mismatch", {
      file: ".env.development.local",
      configured: "https://attacker.test",
      recorded: "https://example.test",
    }),
    hint: "Put back the server zitadel.json named, or set ZITADEL_URL in {file} to the server the project is on.",
    next: undefined,
  },
] as const;

describe("PROJECT_WORDINGS", () => {
  it.each(rows)("words $reason with its hint and next command", ({ reason, hint, next }) => {
    expect(PROJECT_WORDINGS[reason]).toEqual(next === undefined ? { hint } : { hint, next });
  });

  it.each(rows)(
    "fills every placeholder of $reason from the facts it states",
    ({ error, reason }) => {
      const placeholders = [...PROJECT_WORDINGS[reason].hint.matchAll(/\{([\w-]+)\}/g)].map(
        (match) => {
          return match[1];
        },
      );

      for (const name of placeholders) {
        expect(Object.keys(error.details)).toContain(name);
      }
    },
  );
});
