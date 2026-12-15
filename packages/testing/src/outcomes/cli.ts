#!/usr/bin/env node
import { execFileSync } from "node:child_process";
import { mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { parseArgs } from "node:util";

import { bootLocalServer } from "../lifecycle";
import { runOutcomeChecks } from "./checks";
import { formatReport } from "./report";

const USAGE = `Usage: zitadel-check [dir] [--baseline <dir|git:REF>] [--revert] [--accept <id>] [--server <url>] [--json]

Checks a change to the login by what people can do: sign up, sign in, use
their provider and their second factor, and whether people who signed up
before the change still get in. Boots a throwaway local instance unless
--server names one.

  dir                 folder holding .zitadel/ (default: current directory)
  --baseline <dir>    the configuration before the change; git:HEAD reads it
                      from the repository, so an agent checks its edit against
                      the last commit
  --revert            also check the way back: people who signed up under the
                      change still get in once the baseline is applied again
  --accept <id>       a check the change means to fail, by the id the report
                      prints: mfa-off, connection-off:google, signup:password,
                      … Repeatable

.zitadel/checks.json may list checks that must always pass, before and after
any change: { "require": ["signup:google", "existing:password", "mfa"] }
  --server <url>      check on this instance instead of booting one
  --json              print the report as JSON
`;

async function main(): Promise<number> {
  const { values, positionals } = parseArgs({
    allowPositionals: true,
    options: {
      baseline: { type: "string" },
      accept: { type: "string", multiple: true },
      revert: { type: "boolean", default: false },
      server: { type: "string" },
      json: { type: "boolean", default: false },
      help: { type: "boolean", short: "h", default: false },
    },
  });
  if (values.help) {
    process.stdout.write(USAGE);
    return 0;
  }
  const configDir = resolve(positionals[0] ?? ".");
  if (values.revert && !values.baseline) {
    process.stderr.write("--revert needs --baseline: the configuration to revert to\n");
    return 2;
  }
  const cleanup: (() => Promise<void> | void)[] = [];
  try {
    const baselineDir = values.baseline ? baseline(values.baseline, configDir, cleanup) : undefined;
    let baseUrl = values.server;
    if (!baseUrl) {
      log(values.json, "Starting a local instance …");
      const server = await bootLocalServer();
      cleanup.push(() => server.stop());
      baseUrl = server.baseUrl;
    }
    log(values.json, `Checking ${configDir}${baselineDir ? ` against ${values.baseline}` : ""} …`);
    const report = await runOutcomeChecks({
      configDir,
      baselineDir,
      baseUrl,
      accept: values.accept,
      revert: values.revert,
    });
    process.stdout.write(
      values.json ? `${JSON.stringify(report, null, 2)}\n` : `${formatReport(report)}\n`,
    );
    return report.ok ? 0 : 1;
  } finally {
    for (const step of cleanup.reverse()) {
      await step();
    }
  }
}

/** A baseline folder, or one exported from git when the value is `git:REF`. */
function baseline(value: string, configDir: string, cleanup: (() => void)[]): string {
  if (!value.startsWith("git:")) {
    return resolve(value);
  }
  const ref = value.slice(4) || "HEAD";
  const dir = mkdtempSync(join(tmpdir(), "zitadel-check-baseline-"));
  cleanup.push(() => rmSync(dir, { recursive: true, force: true }));
  const prefix = execFileSync("git", ["rev-parse", "--show-prefix"], {
    cwd: configDir,
    encoding: "utf8",
  }).trim();
  const archive = execFileSync("git", ["archive", "--format=tar", ref, `${prefix}.zitadel`], {
    cwd: configDir,
    maxBuffer: 64 * 1024 * 1024,
  });
  execFileSync(
    "tar",
    [
      "-x",
      "-C",
      dir,
      ...(prefix ? ["--strip-components", String(prefix.split("/").filter(Boolean).length)] : []),
    ],
    {
      input: archive,
    },
  );
  return dir;
}

function log(json: boolean | undefined, message: string): void {
  if (!json) {
    process.stderr.write(`${message}\n`);
  }
}

main().then(
  (code) => process.exit(code),
  (error: unknown) => {
    process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`);
    process.exit(2);
  },
);
