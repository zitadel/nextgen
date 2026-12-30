import { execFileSync } from "node:child_process";
import { cp, mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterAll, describe, expect, it } from "vitest";

import {
  base,
  removeGoogle,
  scenarioDirs,
  scenarios,
  unchanged,
  type Scenario,
} from "../../examples/checks/scenarios";
import { runCli, type RunCliResult } from "../../src/cli";

const serverBinary = process.env.ZITADEL_SERVER_BINARY;

/** One check as `zitadel check --json` reports it, as far as these tests read it. */
interface ReportedCheck {
  id: string;
  title: string;
  status: "passed" | "failed" | "unverified" | "accepted";
  explanation?: string;
  suggested_fix?: string;
}

/** What `zitadel check --json` reports of a run: as `data` when it passed, as `details` when not. */
interface Reported {
  verdict: "passed" | "failed" | "unverified";
  checks: ReportedCheck[];
  login: "flow" | "calls" | "app";
  baseline: { commit: string } | { folder: string } | null;
  throwaway_server: boolean;
}

// `zitadel check` is the CLI's own command on the same engine as `runChecks`,
// so these runs show what only the command adds: the baseline read from a
// commit, the server it starts and stops for itself, its exit code, and what
// it says about a check that did not pass. Run via
// `turbo run test:integration --filter=@zitadel/testing`, as checks.test.ts.
describe.skipIf(!serverBinary)("zitadel check (the CLI command, real instance)", () => {
  const repositories: string[] = [];

  afterAll(async () => {
    for (const dir of repositories) {
      await rm(dir, { recursive: true, force: true });
    }
  });

  /**
   * A repository whose commit holds the configuration from before a
   * scenario's change, and whose working tree holds the change.
   */
  async function aRepositoryOf(id: string): Promise<string> {
    const scenario = scenarioOf(id);
    const dir = await mkdtemp(join(tmpdir(), "zitadel-check-test-"));
    repositories.push(dir);
    await cp(base, dir, { recursive: true });
    if (scenario.before) {
      await scenario.before(dir);
    }
    git(dir, "init", "--quiet", "--initial-branch=main");
    git(dir, "add", "--all");
    git(dir, "commit", "--quiet", "--no-verify", "--message=before the change");
    await scenario.edit(dir);
    return dir;
  }

  it("passes a change that keeps everyone signing in, against what is committed", async () => {
    const dir = await aRepositoryOf("2a");

    const result = await check(dir, "--baseline", "git:HEAD", "--json");

    expect(result.exitCode, result.stdout || result.stderr).toBe(0);
    const reported = (JSON.parse(result.stdout) as { data: Reported }).data;
    expect(reported.verdict).toBe("passed");
    expect(reported.checks.length).toBeGreaterThan(0);
    expect(reported.checks.map((one) => one.status)).toEqual(reported.checks.map(() => "passed"));
    expect(reported.baseline).toEqual({ commit: "HEAD" });
    expect(reported.throwaway_server).toBe(true);
  });

  it("fails a change that locks people out, saying what happened to each of them", async () => {
    const dir = await aRepositoryOf("2b");

    const result = await check(dir, "--baseline", "git:HEAD", "--json");

    expect(result.exitCode, result.stdout || result.stderr).toBe(3);
    const envelope = JSON.parse(result.stdout) as { code: string; details: Reported };
    expect(envelope.code).toBe("E_VALIDATION");
    expect(envelope.details.verdict).toBe("failed");
    const failed = envelope.details.checks.filter((one) => one.status === "failed");
    expect(failed).toHaveLength(scenarioOf("2b").fails.length);
    for (const part of scenarioOf("2b").fails) {
      expect(failed.some((one) => one.title.includes(part))).toBe(true);
    }
    for (const one of failed) {
      expect(one.explanation, one.id).toBeTruthy();
      expect(one.suggested_fix, one.id).toBeTruthy();
    }
  });

  it("shows a person the failure, its fix and the flag that goes ahead anyway", async () => {
    const dir = await aRepositoryOf("2b");

    const result = await check(dir, "--baseline", "git:HEAD");

    expect(result.exitCode, result.stdout || result.stderr).toBe(3);
    for (const part of scenarioOf("2b").fails) {
      expect(result.stderr).toContain(`✗ ${part}`);
    }
    expect(result.stderr).toContain("Suggested fix: ");
    expect(result.stderr).toContain("pass --accept ");
    expect(result.stderr).toContain("Your project was not touched.");
  });

  it("makes the sign-in calls for a project that stores no flow", async () => {
    const { configDir, remove } = await scenarioDirs(unchanged, async (dir) => {
      await removeGoogle(dir);
      await rm(join(dir, ".zitadel", "flows"), { recursive: true });
    });

    const result = await check(configDir, "--json").finally(remove);

    expect(result.exitCode, result.stdout || result.stderr).toBe(0);
    const { login, verdict, checks } = (JSON.parse(result.stdout) as { data: Reported }).data;
    expect({ login, verdict }).toEqual({ login: "calls", verdict: "passed" });
    expect(checks.map((one) => one.id)).toContain("profile:passkey");
  });

  it("starts a server that takes no certificate from the shell", async () => {
    // With one the server also listens on every interface. These name no file,
    // so a server that saw them would refuse to start.
    const { configDir, remove } = await scenarioDirs(unchanged, removeGoogle);
    const missing = join(configDir, "missing.pem");

    const result = await runCli({
      args: ["check", "--cwd", configDir, "--json"],
      env: { ZITADEL_TELEMETRY: "0", TLS_CERT_FILE: missing, TLS_KEY_FILE: missing },
    }).finally(remove);

    expect(result.exitCode, result.stdout || result.stderr).toBe(0);
  });

  it("leaves the working tree and the repository as they were", async () => {
    const dir = await aRepositoryOf("2a");
    const before = git(dir, "status", "--porcelain=v1", "--untracked-files=all");

    await check(dir, "--baseline", "git:HEAD", "--json");

    expect(git(dir, "status", "--porcelain=v1", "--untracked-files=all")).toBe(before);
    expect(git(dir, "stash", "list")).toBe("");
  });
});

function scenarioOf(id: string): Scenario {
  const scenario = scenarios.find((one) => one.id === id);
  if (!scenario) {
    throw new Error(`no scenario ${id}`);
  }
  return scenario;
}

/** Runs `zitadel check` in `dir`, on a server the run starts for itself. */
function check(dir: string, ...args: string[]): Promise<RunCliResult> {
  return runCli({
    args: ["check", "--cwd", dir, ...args],
    env: { ZITADEL_TELEMETRY: "0" },
  });
}

/** Runs git in `dir` as nobody in particular, whatever the machine's own git configuration says. */
function git(dir: string, ...args: string[]): string {
  return execFileSync(
    "git",
    [
      "-c",
      "user.name=check",
      "-c",
      "user.email=check@example.com",
      "-c",
      "commit.gpgsign=false",
      ...args,
    ],
    { cwd: dir, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] },
  );
}
