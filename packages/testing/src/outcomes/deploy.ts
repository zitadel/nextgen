import { type Deploy, DeployRefusal } from "@zitadel/login-checks";

import { runCli, tail } from "../cli";

/**
 * Deploys a throwaway project's folder the way a developer would: with
 * `zitadel deploy`, run as its own process.
 */
export const deployWithCli: Deploy = async ({ dir, baseUrl, message }) => {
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
    // Throwaway deploys are not usage: keep them out of the CLI's analytics.
    env: { ZITADEL_TELEMETRY: "0" },
  });
  if (result.exitCode !== 0) {
    throw deployRefusal(result.stdout, result.stderr);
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
 * What a deploy that failed said, and what it suggests doing about it: the
 * message and the hint of its error envelope, or the end of its output when
 * it left no envelope.
 */
function deployRefusal(stdout: string, stderr: string): DeployRefusal {
  try {
    const envelope = JSON.parse(stdout) as { message?: unknown; hint?: unknown };
    if (typeof envelope.message === "string" && envelope.message !== "") {
      return new DeployRefusal(
        envelope.message,
        typeof envelope.hint === "string" ? envelope.hint : undefined,
      );
    }
  } catch {
    // No envelope: the output is all there is.
  }
  return new DeployRefusal(tail(stdout) || tail(stderr) || "no output");
}
