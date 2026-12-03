import { spawnSync } from "node:child_process";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

const packageRoot = resolve(import.meta.dirname, "..", "..");

/**
 * Calls `useSession()` outside a component in a process of its own, as an app's module would, and
 * prints the code of the error it throws. Qwik's scheduler holds a message port open, so the process
 * exits on a timer queued after the call: an error Qwik throws again later is queued before it.
 */
const OUTSIDE_COMPONENT = `
import { useSession } from "@zitadel/sdk-qwik";
try {
  useSession();
} catch (error) {
  console.log(error.code);
}
setTimeout(() => {
  process.exit(0);
}, 0);
`;

/**
 * Runs the call against the built package with Qwik's development build, which reports a hook
 * called outside a component, and returns what the process did.
 *
 * @returns The process's standard output, standard error and exit status.
 */
function callOutsideComponent(): { stdout: string; stderr: string; status: number | null } {
  const run = spawnSync(
    process.execPath,
    ["--conditions=development", "--input-type=module", "-e", OUTSIDE_COMPONENT],
    {
      cwd: packageRoot,
      encoding: "utf8",
    },
  );
  return {
    stdout: run.stdout,
    stderr: run.stderr,
    status: run.status,
  };
}

describe("useBindResource() outside a component", () => {
  it("throws the error that names the hook", () => {
    expect(callOutsideComponent().stdout.trim()).toBe("E_ZITADEL_HOOK_OUTSIDE_COMPONENT");
  });

  it("logs no Qwik error before it throws", () => {
    expect(callOutsideComponent().stderr).not.toContain("QWIK ERROR");
  });

  it("throws nothing later, after the call returns", () => {
    expect(callOutsideComponent().status).toBe(0);
  });
});
