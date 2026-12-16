import { type Apply, ApplyRefusal } from "@zitadel/checks";

import { runCli, tail } from "../cli";

/**
 * Applies a throwaway project's folder with the CLI, run as its own process.
 */
export const applyWithCli: Apply = async ({ dir, baseUrl, message }) => {
  const result = await runCli({
    args: [
      "deploy",
      "--message",
      message,
      "--server",
      baseUrl,
      "--non-interactive",
      // The project is throwaway and the checks judge who is locked out;
      // deploy's own lockout question would stop them before they look.
      "--force",
      "--json",
      "-c",
      dir,
    ],
    // Throwaway applies are not usage: keep them out of the CLI's analytics.
    env: { ZITADEL_TELEMETRY: "0" },
  });
  if (result.exitCode !== 0) {
    throw applyRefusal(result.stdout, result.stderr);
  }
  return { warnings: deployWarnings(result.stdout) };
};

/**
 * What deploy warned about on success, such as existing users the new
 * configuration leaves without a way to sign in: its own lockout scan.
 */
function deployWarnings(stdout: string): string[] {
  try {
    const envelope = JSON.parse(stdout) as { warnings?: unknown };
    return Array.isArray(envelope.warnings)
      ? envelope.warnings.filter((warning): warning is string => typeof warning === "string")
      : [];
  } catch {
    return [];
  }
}

/**
 * What an apply that failed said, and what it suggests doing about it: the
 * message and the hint of its error envelope, or the end of its output when
 * it left no envelope.
 */
function applyRefusal(stdout: string, stderr: string): ApplyRefusal {
  try {
    const envelope = JSON.parse(stdout) as { message?: unknown; hint?: unknown };
    if (typeof envelope.message === "string" && envelope.message !== "") {
      return new ApplyRefusal(
        envelope.message,
        typeof envelope.hint === "string" ? envelope.hint : undefined,
      );
    }
  } catch {
    // No envelope: the output is all there is.
  }
  return new ApplyRefusal(tail(stdout) || tail(stderr) || "no output");
}
