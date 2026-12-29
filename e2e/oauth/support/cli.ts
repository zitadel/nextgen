import { spawn } from "node:child_process";
import { mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { test as base } from "@zitadel/testing/playwright";

import { workspaceRoot } from "../../playwright.shared";

/** The part of the CLI's stored sign-in the spec reads and ages. */
interface StoredSignIn {
  access_token_expires_at: string;
  refresh_token: string;
}

interface Exited {
  code: number | null;
  /** The `--json` envelope, or undefined when stdout is not one. */
  envelope?: unknown;
}

/** The built CLI on a machine of its own: no project, and no sign-in yet. */
class Cli {
  private readonly home: string;

  constructor(home: string) {
    this.home = home;
  }

  /** Where the CLI keeps its sign-ins. */
  get credentials(): string {
    return join(this.home, "zitadel/cli/credentials.json");
  }

  /** Starts a command; `output` is what it printed so far, on both streams. */
  start(...args: string[]): { output: () => string; exited: Promise<Exited> } {
    const child = spawn(process.execPath, [join(workspaceRoot, "apps/cli/bin/run.js"), ...args], {
      cwd: this.home,
      env: { ...process.env, XDG_CONFIG_HOME: this.home, ZITADEL_TELEMETRY: "0" },
      stdio: ["ignore", "pipe", "pipe"],
    });
    let stdout = "";
    let stderr = "";
    child.stdout.setEncoding("utf8").on("data", (chunk: string) => {
      stdout += chunk;
    });
    child.stderr.setEncoding("utf8").on("data", (chunk: string) => {
      stderr += chunk;
    });
    return {
      output: () => stdout + stderr,
      exited: new Promise((resolve, reject) => {
        child.on("error", reject);
        child.on("close", (code) => resolve({ code, envelope: parsed(stdout) }));
      }),
    };
  }

  /**
   * Makes the stored access token look expired, which is all the CLI goes by
   * to renew it, and returns the sign-in it found.
   */
  async expireAccessToken(): Promise<StoredSignIn> {
    const file = JSON.parse(await readFile(this.credentials, "utf8")) as {
      servers: Record<string, StoredSignIn>;
    };
    const [signIn] = Object.values(file.servers);
    if (!signIn) {
      throw new Error("the CLI holds no sign-in");
    }
    signIn.access_token_expires_at = new Date(0).toISOString();
    await writeFile(this.credentials, JSON.stringify(file));
    return signIn;
  }
}

function parsed(stdout: string): unknown {
  try {
    return JSON.parse(stdout);
  } catch {
    return undefined;
  }
}

/** The kit's test, with the CLI. Its home is outside the results, which CI uploads: it holds tokens. */
export const test = base.extend<{ cli: Cli }>({
  // biome-ignore lint/correctness/noEmptyPattern: Playwright fixture signature requires the destructuring pattern
  cli: async ({}, use) => {
    const home = await mkdtemp(join(tmpdir(), "zitadel-e2e-cli-"));
    await use(new Cli(home));
    await rm(home, { recursive: true, force: true });
  },
});
