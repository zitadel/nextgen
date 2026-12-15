import { describe, expect, it } from "vitest";

import { SERVER } from "@/constants";
import { ENVIRONMENT_WORDINGS } from "@/cli/core/error-support/environment";
import type { Wordings } from "@/cli/core/error-support/wording";
import { EnvironmentError, type EnvironmentReason } from "@/lib/environment";

/**
 * A failure of one reason, made the way the library makes it.
 *
 * @param reason - The reason.
 * @param details - The facts the library states with it.
 * @returns The failure.
 */
function failure(reason: EnvironmentReason, details?: Record<string, unknown>): EnvironmentError {
  return new EnvironmentError(`failed: ${reason}`, { code: "E_VALIDATION", reason, details });
}

/**
 * The advice the table gives a failure, computed when the reason takes a function.
 *
 * @param error - The failure.
 * @param cwd - The folder the run acts on.
 * @returns The advice.
 */
function adviceOf(error: EnvironmentError, cwd: string) {
  const wording: Wordings<EnvironmentReason, EnvironmentError>[EnvironmentReason] =
    ENVIRONMENT_WORDINGS[error.reason];
  return typeof wording === "function" ? wording(error, cwd) : wording;
}

const rows = [
  {
    reason: "environment-flags-conflict",
    error: failure("environment-flags-conflict"),
    hint: "--env picks the .env.<name>.local files; --env-file names one file outright.",
  },
  {
    reason: "environment-name-invalid",
    error: failure("environment-name-invalid", { environment: "../evil", source: "--env" }),
    hint: 'The {source} environment name may use only letters, digits, dot, dash and underscore, may not contain "..", and may not be `local` or end in `.local`. Pass a safe --env or set ZITADEL_ENV.',
  },
  {
    reason: "environment-server-invalid",
    error: failure("environment-server-invalid", { source: ".env" }),
    hint: `Fix or remove ZITADEL_URL in {source}; it must be a URL such as ${SERVER}.`,
  },
] as const;

describe("ENVIRONMENT_WORDINGS", () => {
  it.each(rows)("words $reason with its hint", ({ reason, hint }) => {
    expect(ENVIRONMENT_WORDINGS[reason]).toEqual({ hint });
  });

  it("words a file that is missing with no hint and no next command", () => {
    expect(ENVIRONMENT_WORDINGS["environment-file-missing"]).toEqual({});
  });

  it.each(rows)("fills every placeholder of $reason from the facts it states", ({ error }) => {
    const advice = adviceOf(error, "/work");
    const placeholders = [...(advice.hint ?? "").matchAll(/\{([\w-]+)\}/g)].map((match) => {
      return match[1];
    });

    for (const name of placeholders) {
      expect(Object.keys(error.details)).toContain(name);
    }
  });
});

describe("the missing-variable wording", () => {
  const consulted = ["process environment", ".env.development.local", ".env"];
  const unbound = {
    environment: "development",
    variable: "ZITADEL_PROJECT_ID",
    consulted,
    env_file: null,
    bound: false,
    bound_file: ".env.development.local",
    has_project_id: false,
    cwd: process.cwd(),
  };

  it("points an unbound development environment at project create in the folder it acts on", () => {
    const advice = adviceOf(failure("environment-variable-missing", unbound), process.cwd());

    expect(advice).toEqual({
      hint: "Consulted, in order: process environment, .env.development.local, .env. Set ZITADEL_PROJECT_ID in .env.development.local or the process environment, or create the project.",
      next: [{ id: "project:create", flags: { origin: "<url>" } }],
    });
  });

  it("names the folder project create runs in when it is not the shell's", () => {
    const advice = adviceOf(
      failure("environment-variable-missing", { ...unbound, cwd: "/elsewhere" }),
      "/elsewhere",
    );

    expect(advice.next).toEqual([
      { id: "project:create", flags: { origin: "<url>", cwd: "/elsewhere" } },
    ]);
  });

  it("suggests no command for an unbound environment that is not the development one", () => {
    const advice = adviceOf(
      failure("environment-variable-missing", { ...unbound, environment: "production" }),
      process.cwd(),
    );

    expect(advice.next).toEqual([]);
  });

  it("points an --env-file run at that file, with no command to run", () => {
    const advice = adviceOf(
      failure("environment-variable-missing", { ...unbound, env_file: "ci.env" }),
      process.cwd(),
    );

    expect(advice).toEqual({
      hint: "Consulted, in order: process environment, .env.development.local, .env. Set ZITADEL_PROJECT_ID in ci.env or the process environment.",
    });
  });

  it("points a bound environment at its own file, with no command to run", () => {
    const advice = adviceOf(
      failure("environment-variable-missing", {
        ...unbound,
        environment: "production",
        bound: true,
        has_project_id: true,
        bound_file: ".env.production.local",
      }),
      process.cwd(),
    );

    expect(advice).toEqual({
      hint: "Consulted, in order: process environment, .env.development.local, .env. Set ZITADEL_PROJECT_ID in .env.production.local or the process environment.",
    });
  });
});
