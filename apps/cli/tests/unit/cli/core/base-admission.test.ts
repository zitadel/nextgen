import { Config, Flags } from "@oclif/core";
import { describe, expect, it } from "vitest";
import { z } from "zod";

import { type Admitted, BaseCommand } from "@/cli/core";
import { reads, whole } from "@/cli/core/flags";
import type { CommandResult } from "@/cli/core";
import { Ttl, TtlError } from "@/lib/ttl";
import { cliPackageRoot } from "@tests/helpers/oclif-build";
import { rejectionOf } from "@tests/helpers/thrown-value";

const config = await Config.load(cliPackageRoot);

class Admission extends BaseCommand {
  static override strict = false;

  static override flags = {
    "client-id": Flags.string(),
    port: Flags.custom<number>({
      parse: reads({
        schema: whole.pipe(z.number().min(1).max(65_535)),
        refusal: {
          message: "{value} is not a TCP port",
        },
      }),
    })(),
    ttl: Flags.custom<Ttl>({
      parse: reads({
        schema: z.string().transform((input) => {
          return Ttl.parse(input);
        }),
        refusal: {
          message: "{problem}",
        },
      }),
    })(),
  };

  public received: Admitted<typeof Admission> | undefined;

  protected async execute(input: Admitted<typeof Admission>): Promise<CommandResult> {
    this.received = input;
    return { summary: { title: "Done", sections: [] }, status: "ok", data: {} };
  }
}

function command(argv: string[]): Admission {
  return new Admission(argv, config);
}

describe("the lifecycle every command shares", () => {
  it("hands execute a flag read as code reads it, not as the command line spells it", async () => {
    const admitted = command(["--client-id", "abc"]);

    await admitted.run();

    expect(admitted.received?.flags.clientId).toBe("abc");
  });

  it("hands execute the positional words a non-strict command takes", async () => {
    const admitted = command(["one", "two"]);

    await admitted.run();

    expect(admitted.received?.argv).toEqual(["one", "two"]);
  });

  it("refuses a flag the command does not accept before execute runs", async () => {
    const admitted = command(["--port", "0"]);

    await expect(admitted.run()).rejects.toMatchObject({
      code: "E_VALIDATION",
      message: "0 is not a TCP port",
    });
    expect(admitted.received).toBeUndefined();
  });

  it("puts back the message a flag raised, which oclif rewrites with its own prefix", async () => {
    const admitted = command(["--port", "0"]);

    await expect(admitted.run()).rejects.toMatchObject({
      message: "0 is not a TCP port",
    });
  });

  it("puts back the message of a library error a flag's parser raised", async () => {
    const admitted = command(["--ttl", "soon"]);

    const error = await rejectionOf(() => {
      return admitted.run();
    });

    expect(error).toBeInstanceOf(TtlError);
    expect(error).toMatchObject({
      message: "soon is not a valid ttl",
    });
  });
});
