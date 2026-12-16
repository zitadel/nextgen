import { describe, expect, it } from "vitest";

import { LocalServerCommand } from "@/cli/commands/server-command";
import { BaseCommand } from "@/cli/core";
import { WORDINGS, wordedError } from "@/cli/core/advice";
import { ZitadelError } from "@/lib/errors";
import { Spelling } from "@/lib/suggestion";
import { LocalServerError, type LocalServerErrorKind } from "@/lib/server";
import { aConfigAt } from "@tests/helpers/suggestions";

/** A local-server command that records the failure envelope it would print. */
class Failing extends LocalServerCommand(BaseCommand, "exact") {
  public static override readonly id = "failing-server-test";
  public readonly json: unknown[] = [];

  public override jsonEnabled(): boolean {
    return true;
  }

  public override logJson(json: unknown): void {
    this.json.push(json);
  }

  protected async execute(): Promise<never> {
    throw new Error("unused");
  }

  public async failWith(error: Error): Promise<void> {
    await this.toMeta({ "no-telemetry": true }, { source: "mock" });
    try {
      await this.catch(error);
    } catch {
      /* catch() ends by throwing oclif's ExitError */
    }
  }
}

const VERSION = "0.0.0-test";

/** A hint as the reader sees it: each `zitadel …` command in public form. */
function publicHint(hint: string): string {
  return hint
    .replace(/`zitadel ([^`]*)`/g, (_match, args: string) => {
      return Spelling.at(VERSION).command(args);
    })
    .replaceAll("`", "");
}

const KINDS: readonly LocalServerErrorKind[] = [
  "not-running",
  "not-responding",
  "not-started",
  "record-unreadable",
  "record-malformed",
  "admin-unreadable",
  "admin-malformed",
  "admin-not-found",
  "env-unreadable",
  "package-missing",
  "cannot-launch",
  "docker-failed",
  "start-in-progress",
  "session-exchange-failed",
  "platform-missing",
  "processes-did-not-stop",
  "docker-unavailable",
  "no-free-port",
  "port-in-use",
  "server-exited",
  "server-unready",
  "server-start-left-running",
  "existing-server-did-not-stop",
  "not-a-directory",
  "processes-unlistable",
  "permit-mismatch",
  "server-did-not-stop",
];

/** The hint the table words a local-server failure with, before it is spelled out. */
function wordedHint(error: LocalServerError): string | undefined {
  return WORDINGS[error.kind]?.hint;
}

describe("BaseCommand advice for failures of the local server", () => {
  it.each(KINDS)("adds the advice for a %s failure of the local server", async (kind) => {
    const command = new Failing([], aConfigAt(VERSION));

    const error = new LocalServerError(kind, "E_VALIDATION", "It failed", { fact: 1 });

    await command.failWith(error);

    expect(command.json).toEqual([
      expect.objectContaining({
        status: "error",
        message: "It failed",
        hint: publicHint(wordedHint(error) ?? ""),
        details: expect.objectContaining({ fact: 1 }),
      }),
    ]);
  });

  it("leaves a failure that is not the local server's as it was", async () => {
    const command = new Failing([], aConfigAt(VERSION));

    await command.failWith(new Error("something else"));

    expect(command.json).toEqual([
      expect.objectContaining({ status: "error", message: "something else" }),
    ]);
  });

  it("names the file a failure is about in its hint", async () => {
    const command = new Failing([], aConfigAt(VERSION));

    await command.failWith(
      new LocalServerError("admin-unreadable", "E_VALIDATION", "It failed", {
        path: "/p/admin.json",
      }),
    );

    expect(command.json).toEqual([
      expect.objectContaining({ hint: expect.stringContaining("Check that /p/admin.json is") }),
    ]);
  });

  it("aims the recovery of a malformed record at the folder that holds it", async () => {
    const command = new Failing([], aConfigAt(VERSION));

    await command.failWith(
      new LocalServerError("record-malformed", "E_VALIDATION", "It failed", {
        directory: "/parent",
      }),
    );

    expect(JSON.stringify(command.json)).toContain("--cwd /parent");
  });

  it("removes a malformed admin file before it resets", async () => {
    const command = new Failing([], aConfigAt(VERSION));

    await command.failWith(
      new LocalServerError("admin-malformed", "E_VALIDATION", "It failed", {
        path: "/p/admin.json",
      }),
    );

    expect(JSON.stringify(command.json)).toContain("rm /p/admin.json");
  });

  it("quotes the admin file it asks to remove when its path has a space", async () => {
    const command = new Failing([], aConfigAt(VERSION));

    await command.failWith(
      new LocalServerError("admin-malformed", "E_VALIDATION", "It failed", {
        path: "/my dir/admin.json",
      }),
    );

    expect(JSON.stringify(command.json)).toContain("rm '/my dir/admin.json'");
  });

  it("hands over the retargeted arguments when the record is in another folder", async () => {
    const command = new Failing([], aConfigAt(VERSION));

    await command.failWith(
      new LocalServerError("record-malformed", "E_VALIDATION", "It failed", {
        directory: "/my dir",
      }),
    );

    expect(command.json).toEqual([
      expect.objectContaining({
        details: expect.objectContaining({
          suggested_args: [
            ["reset", "--force", "--cwd", "/my dir"],
            ["start", "--cwd", "/my dir"],
          ],
        }),
      }),
    ]);
  });

  it("keeps a command written as text when the failure names another folder", async () => {
    const command = new Failing([], aConfigAt(VERSION));

    await command.failWith(
      new LocalServerError("package-missing", "E_VALIDATION", "It failed", {
        directory: "/elsewhere",
      }),
    );

    expect(command.json).toEqual([expect.objectContaining({ status: "error" })]);
    expect(JSON.stringify(command.json)).toContain("npm");
  });

  it.each(["admin-not-found", "session-exchange-failed"] as const)(
    "never has an agent run a reset for a %s failure",
    (kind) => {
      const worded = wordedError(
        new LocalServerError(kind, "E_VALIDATION", "It failed", { fact: 1 }),
        "",
      );

      expect(worded).toBeInstanceOf(ZitadelError);
      expect(
        (worded instanceof ZitadelError ? (worded.nextCommands ?? []) : []).filter((step) => {
          return typeof step === "object" && step.id === "reset";
        }),
      ).toEqual([]);
    },
  );
});
