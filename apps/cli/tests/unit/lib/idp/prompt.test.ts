import { Readable } from "node:stream";

import { describe, expect, it } from "vitest";

import { Ui } from "@/lib/ui";
import type { Questions } from "@/lib/ui";
import { CredentialPrompt, type PromptRun } from "@/lib/idp";
import { pipedFrom } from "@/lib/suggestion";
import { aSuggest } from "@tests/helpers/suggestions";
import { QuestionError } from "@/lib/ui/errors";
import {
  acmeSelection,
  clientId,
  clientSecret,
  googleSelection,
  secretVariable,
} from "@tests/helpers/idp-values";

/**
 * How a run asks: nobody to ask, so only a flag or a pipe answers.
 *
 * @param piped - What was piped in on stdin; `undefined` stands for a terminal.
 * @returns The asker.
 */
function asking(piped: string | undefined): Questions {
  const stdin =
    piped === undefined
      ? Object.assign(Readable.from([]), { isTTY: true })
      : Readable.from([piped]);
  return Ui.asker({ interactive: false, force: false, stdin });
}

/**
 * A prompt for a run.
 *
 * @param overrides - What differs from a new Google connection in a published build.
 * @returns The prompt.
 */
function promptFor(overrides: Partial<PromptRun> = {}): CredentialPrompt {
  return new CredentialPrompt({
    selection: googleSelection,
    reused: false,
    secretVariable: secretVariable("google"),
    ask: asking("shh\n"),
    developmentBuild: false,
    retry: async (clientId, piped) => {
      const command = aSuggest(
        {},
        "1.0.0",
      )({
        id: "auth-method:sso:enable",
        flags: { provider: "google", clientId },
      });

      return piped ? pipedFrom("CLIENT_SECRET", command) : command;
    },
    ...overrides,
  });
}

describe("CredentialPrompt.ask for a new connection", () => {
  it("takes the client id from the flag and the secret from stdin", async () => {
    const given = await promptFor().ask(clientId("abc"));

    expect(given).toEqual({
      endpoints: undefined,
      clientId: "abc",
      secret: clientSecret("shh"),
    });
  });

  it("refuses a run with no client id", async () => {
    const asked = promptFor().ask(undefined);

    await expect(asked).rejects.toBeInstanceOf(QuestionError);
    await expect(asked).rejects.toMatchObject({ message: expect.stringContaining("client id") });
  });

  it("offers the retry the command supplied when the client id is missing", async () => {
    const asked = promptFor().ask(undefined);

    await expect(asked).rejects.toMatchObject({
      adviceFacts: { retry: expect.stringContaining("auth-method sso enable --provider google") },
    });
  });

  it("refuses a run with no secret on stdin, naming the variable", async () => {
    const asked = promptFor({ ask: asking(undefined) }).ask(clientId("abc"));

    await expect(asked).rejects.toMatchObject({
      message: expect.stringContaining(secretVariable("google")),
    });
  });

  it("offers no retry when the command supplied none", async () => {
    const asked = promptFor({
      selection: acmeSelection,
      retry: async () => {
        return undefined;
      },
    }).ask(undefined);

    await expect(asked).rejects.toMatchObject({ adviceFacts: { retry: undefined } });
  });

  it("does not ask a custom connection where the provider answers", async () => {
    const given = await promptFor({ selection: acmeSelection, developmentBuild: true }).ask(
      clientId("abc"),
    );

    expect(given.endpoints).toBeUndefined();
  });
});

describe("CredentialPrompt.ask for a reused connection", () => {
  it("asks for nothing the run was not given", async () => {
    const given = await promptFor({ reused: true, ask: asking(undefined) }).ask(undefined);

    expect(given).toEqual({ endpoints: undefined, clientId: undefined, secret: undefined });
  });

  it("keeps the client id the flag gave", async () => {
    const given = await promptFor({ reused: true, ask: asking(undefined) }).ask(clientId("abc"));

    expect(given.clientId).toBe("abc");
  });

  it("takes a secret piped on stdin, to replace the one the project holds", async () => {
    const given = await promptFor({ reused: true }).ask(undefined);

    expect(given.secret).toBe(clientSecret("shh"));
  });
});
