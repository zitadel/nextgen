import { execFile } from "node:child_process";
import { existsSync } from "node:fs";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { promisify } from "node:util";

import { workspaceRoot } from "../../playwright.shared";

const bin = join(workspaceRoot, "apps", "cli", "bin", "run.js");
const run = promisify(execFile);

/** The JSON envelope a `--json` run prints on stdout. */
export interface Envelope {
  status: string;
  // biome-ignore lint/suspicious/noExplicitAny: the command's own data.
  data: any;
  transcript: string;
}

/**
 * Runs this checkout's built CLI (`turbo run build --filter=@zitadel/cli`) as
 * `zitadel <args> --non-interactive --json` in an empty directory of its own,
 * with `env` added and a home of its own, so no developer sign-in is used;
 * the directory is removed after.
 */
export async function zitadel(args: string[], env: Record<string, string>): Promise<Envelope> {
  if (!existsSync(join(workspaceRoot, "apps", "cli", "dist"))) {
    throw new Error("the CLI is not built: run `turbo run build --filter=@zitadel/cli` first");
  }
  const dir = await mkdtemp(join(tmpdir(), "zitadel-cells-e2e-"));
  const full = [...args, "--non-interactive", "--json"];
  try {
    const { FORCE_COLOR: _forceColor, ...inherited } = process.env;
    const result = await run(process.execPath, [bin, ...full], {
      cwd: dir,
      timeout: 90_000,
      env: {
        ...inherited,
        HOME: dir,
        XDG_CONFIG_HOME: join(dir, ".config"),
        DO_NOT_TRACK: "1",
        ZITADEL_TELEMETRY: "0",
        NO_COLOR: "1",
        ...env,
      },
    }).catch((error: { stdout?: string; stderr?: string }) => error);
    const transcript = `$ zitadel ${full.join(" ")}\n--- stdout\n${result.stdout ?? ""}\n--- stderr\n${result.stderr ?? ""}`;
    try {
      return { ...JSON.parse(result.stdout ?? ""), transcript };
    } catch {
      throw new Error(`the CLI printed no JSON envelope\n${transcript}`);
    }
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}
