import { Args, type Config, Flags, type Interfaces } from "@oclif/core";
import { describe, expect, it } from "vitest";

import { Consent } from "@/lib/consent";
import { BaseCommand } from "@/cli/core";
import { Destructive, type DestructiveChange, Settled } from "@/cli/core/destructive";
import { Previewable } from "@/cli/core/previewable";
import { Promptable } from "@/cli/core/promptable";
import type { CommandResult } from "@/cli/core";
import { answering } from "@tests/helpers/keyboard";
import { ServerCommand } from "@/cli/commands/server-command";

const GATE: Omit<DestructiveChange<string | undefined>, "apply"> = {
  verb: "remove",
  name: "remove API_URL from the project",
  message: "Remove API_URL from the project?",
};

/** How a run was invoked: its arguments, and who can answer. */
type Invocation = {
  argv?: string[];
  force?: boolean;
  interactive?: boolean;
  /** The leading arguments the gate names for its retry. */
  arguments?: string[];
};

/** A destructive command that records what its act was handed. */
class Removing extends Destructive(Previewable(ServerCommand(BaseCommand))) {
  public static override readonly id: string = "variable:rm";
  // Drawn, so a question is clack's prompt, which is the one these tests answer.
  public static override wizard: boolean | undefined = true;
  public static override readonly args = { name: Args.string() };
  public static override readonly flags: Interfaces.FlagInput = {
    preview: Flags.boolean(),
    env: Flags.string(),
    message: Flags.string(),
  };
  public readonly acted: unknown[] = [];
  public readonly ready: unknown[] = [];

  private readonly invocation: Invocation;

  constructor(invocation: Invocation) {
    super(invocation.argv ?? ["API_URL"], {
      version: "1.2.3",
      runHook: async () => ({ successes: [], failures: [] }),
    } as unknown as Config);
    this.invocation = invocation;
  }

  protected async preview(): Promise<never> {
    throw new Error("unused");
  }

  protected async apply(): Promise<never> {
    throw new Error("unused");
  }

  public async remove(
    prepare?: DestructiveChange<string | undefined>["prepare"],
  ): Promise<CommandResult> {
    await this.toMeta(
      {
        "no-telemetry": true,
        force: this.invocation.force ?? false,
      },
      { source: "mock" },
    );
    this.meta = { ...this.meta, nonInteractive: !(this.invocation.interactive ?? false) };
    return this.confirmed<string | undefined>({
      ...GATE,
      ...(this.invocation.arguments === undefined ? {} : { arguments: this.invocation.arguments }),
      prepare,
      apply: async (consent, ready) => {
        this.acted.push(consent);
        this.ready.push(ready);
        return { status: "ok", data: { acted: true }, summary: { title: "Done", sections: [] } };
      },
    });
  }
}

/** A command whose oclif id is missing, as a class run without a manifest has. */
class Unnamed extends Removing {
  public static override readonly id = "";
  public static override readonly args = Removing.args;
}

describe("Destructive", () => {
  describe("confirmed", () => {
    it("declares --force itself, so a command built on it always has the flag its retry sets", () => {
      expect(Removing.baseFlags).toHaveProperty("force");
    });

    it("acts with consent when --force is given", async () => {
      const command = new Removing({ force: true });

      await command.remove();

      expect(command.acted).toEqual([expect.any(Consent)]);
    });

    it("answers with what the act returned", async () => {
      expect(await new Removing({ force: true }).remove()).toMatchObject({
        status: "ok",
        data: { acted: true },
      });
    });

    it("acts with consent when the person says yes", async () => {
      answering(true);
      const command = new Removing({ interactive: true });

      await command.remove();

      expect(command.acted).toEqual([expect.any(Consent)]);
    });

    it("is skipped as <verb>-cancelled when the person says no", async () => {
      answering(false);

      expect(await new Removing({ interactive: true }).remove()).toMatchObject({
        status: "skipped",
        reason: "remove-cancelled",
        summary: { title: "Cancelled" },
      });
    });

    it("does not act when the person says no", async () => {
      answering(false);
      const command = new Removing({ interactive: true });

      await command.remove();

      expect(command.acted).toEqual([]);
    });

    it("refuses without --force when nobody can be asked", async () => {
      await expect(new Removing({}).remove()).rejects.toMatchObject({
        code: "E_CONFIRMATION_REQUIRED",
        message: "Cannot remove API_URL from the project without --force in non-interactive mode",
      });
    });

    it("does not act when it refuses", async () => {
      const command = new Removing({});

      await command.remove().catch(() => undefined);

      expect(command.acted).toEqual([]);
    });

    it("suggests the same invocation again, with --force after its arguments", async () => {
      const command = new Removing({ argv: ["API_URL", "--preview", "--env", "staging"] });

      await expect(command.remove()).rejects.toMatchObject({
        adviceFacts: {
          retry: "npx @zitadel/cli@1.2.3 variable rm API_URL --force --preview --env staging",
        },
      });
    });

    it("leaves the flags that only say how to answer out of the suggestion", async () => {
      const command = new Removing({ argv: ["API_URL", "--json", "-n"] });

      await expect(command.remove()).rejects.toMatchObject({
        adviceFacts: { retry: "npx @zitadel/cli@1.2.3 variable rm API_URL --force" },
      });
    });

    it("quotes an argument the shell would expand in the suggestion", async () => {
      const command = new Removing({ argv: ["https://*.example.com"] });

      await expect(command.remove()).rejects.toMatchObject({
        adviceFacts: {
          retry: "npx @zitadel/cli@1.2.3 variable rm 'https://*.example.com' --force",
        },
      });
    });
    it("hands the act what prepare read", async () => {
      const command = new Removing({ force: true });

      await command.remove(async () => "read");

      expect(command.ready).toEqual(["read"]);
    });

    it("prepares before it asks", async () => {
      const talk = answering(false);
      const askedWhenPrepared: number[] = [];

      await new Removing({ interactive: true }).remove(async () => {
        askedWhenPrepared.push(talk.asked().length);
        return "read";
      });

      expect(askedWhenPrepared).toEqual([0]);
    });

    it("ends the run with a settled result, without asking", async () => {
      const settled = {
        status: "skipped",
        reason: "not-live",
        summary: { title: "Done", sections: [] },
      } as const;

      expect(
        await new Removing({ interactive: true }).remove(async () => new Settled(settled)),
      ).toEqual(settled);
    });

    it("does not ask when prepare settles the run", async () => {
      const talk = answering(true);

      await new Removing({ interactive: true }).remove(
        async () =>
          new Settled({
            summary: { title: "Done", sections: [] },
            status: "skipped",
            reason: "not-live",
          }),
      );

      expect(talk.asked()).toEqual([]);
    });

    it("leaves a URL's credentials out of the suggestion", async () => {
      const command = new Removing({ argv: ["API_URL", "--server", "https://me:secret@host"] });

      await expect(command.remove()).rejects.toMatchObject({
        adviceFacts: {
          retry: "npx @zitadel/cli@1.2.3 variable rm API_URL --force --server https://host",
        },
      });
    });

    it("leaves a password holding an @ out of the suggestion", async () => {
      const command = new Removing({
        argv: ["API_URL", "--server", "https://me:part1@part2@host/path"],
      });

      await expect(command.remove()).rejects.toMatchObject({
        adviceFacts: {
          retry: "npx @zitadel/cli@1.2.3 variable rm API_URL --force --server https://host/path",
        },
      });
    });

    it("keeps an argument typed after a flag once, before --force", async () => {
      const command = new Removing({ argv: ["--message", "restore", "API_URL"] });

      await expect(command.remove()).rejects.toMatchObject({
        adviceFacts: {
          retry: "npx @zitadel/cli@1.2.3 variable rm API_URL --force --message restore",
        },
      });
    });

    it("names the gate's arguments once, in place of one typed after a flag", async () => {
      const command = new Removing({
        argv: ["--message", "restore", "API_URL"],
        arguments: ["API_URL"],
      });

      await expect(command.remove()).rejects.toMatchObject({
        adviceFacts: {
          retry: "npx @zitadel/cli@1.2.3 variable rm API_URL --force --message restore",
        },
      });
    });

    it("keeps a value that starts with a dash as the flag's value", async () => {
      const command = new Removing({ argv: ["API_URL", "--message=--restore"] });

      await expect(command.remove()).rejects.toMatchObject({
        adviceFacts: {
          retry: "npx @zitadel/cli@1.2.3 variable rm API_URL --force --message=--restore",
        },
      });
    });

    it("names the gate's arguments in place of the typed ones", async () => {
      const command = new Removing({ argv: ["--env", "staging"], arguments: ["API_URL"] });

      await expect(command.remove()).rejects.toMatchObject({
        adviceFacts: { retry: "npx @zitadel/cli@1.2.3 variable rm API_URL --force --env staging" },
      });
    });

    it("keeps the arguments after -- last, after --force", async () => {
      const command = new Removing({ argv: ["--env", "staging", "--", "-FOO"] });

      await expect(command.remove()).rejects.toMatchObject({
        adviceFacts: { retry: "npx @zitadel/cli@1.2.3 variable rm --force --env staging -- -FOO" },
      });
    });

    it("leaves a URL's credentials out of the arguments after --", async () => {
      const command = new Removing({ argv: ["--", "https://me:secret@host"] });

      await expect(command.remove()).rejects.toMatchObject({
        adviceFacts: { retry: "npx @zitadel/cli@1.2.3 variable rm https://host --force" },
      });
    });

    it("suggests no empty command word when the command has no id", async () => {
      await expect(new Unnamed({}).remove()).rejects.toMatchObject({
        adviceFacts: { retry: "npx @zitadel/cli@1.2.3 API_URL --force" },
      });
    });
  });
});

/**
 * A command built on the destructive gate alone.
 */
abstract class OnlyDestructive extends Destructive(Previewable(ServerCommand(BaseCommand))) {}

/**
 * A command built on the destructive gate over the questions.
 */
abstract class DestructiveAndAsking extends Destructive(
  Previewable(Promptable(ServerCommand(BaseCommand))),
) {}

describe("Destructive without a dry run", () => {
  it("does not compile on a command that cannot preview", () => {
    // @ts-expect-error a destructive command is a command that changes something, so it previews
    const unchecked = () => Destructive(ServerCommand(BaseCommand));

    expect(unchecked).toBeDefined();
  });
});

describe("Destructive and Promptable", () => {
  it("leaves a destructive command without the questions", () => {
    expect("ask" in OnlyDestructive.prototype).toBe(false);
  });

  it("keeps the gate when a destructive command is built over the questions", () => {
    expect("confirmed" in DestructiveAndAsking.prototype).toBe(true);
  });

  it("keeps the questions when a destructive command is built over them", () => {
    expect("ask" in DestructiveAndAsking.prototype).toBe(true);
  });
});
