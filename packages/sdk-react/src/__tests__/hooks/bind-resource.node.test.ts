import { spawnSync } from "node:child_process";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

const packageRoot = resolve(import.meta.dirname, "..", "..");

/**
 * Calls `useSession()` outside a component in a process of its own, as an app's module would, and
 * prints the code of the error it throws.
 */
const OUTSIDE_COMPONENT = `
import { useSession } from "@zitadel/sdk-react";
try {
  useSession();
} catch (error) {
  console.log(error.code);
}
`;

/**
 * Runs the call against the built package and returns what the process printed.
 *
 * @returns The process's standard output and standard error.
 */
function callOutsideComponent(): { stdout: string; stderr: string } {
  const run = spawnSync(process.execPath, ["--input-type=module", "-e", OUTSIDE_COMPONENT], {
    cwd: packageRoot,
    encoding: "utf8",
  });
  return { stdout: run.stdout, stderr: run.stderr };
}

describe("useBindResource() outside a component", () => {
  it("throws the error that names the hook", () => {
    expect(callOutsideComponent().stdout.trim()).toBe("E_ZITADEL_HOOK_OUTSIDE_COMPONENT");
  });

  it("logs no invalid hook call before it throws", () => {
    expect(callOutsideComponent().stderr).not.toContain("Invalid hook call");
  });
});
