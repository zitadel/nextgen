import type { Config } from "@oclif/core";
import { describe, expect } from "vitest";

import Mcp from "@/cli/commands/mcp";
import { ZitadelError } from "@/lib/errors";
import { it } from "@tests/fixtures";
import { parseFlag } from "@tests/helpers/inputs";
import { rejectionOf } from "@tests/helpers/thrown-value";

const config = {
  version: "0.0.0-test",
  runHook: async () => {
    return {
      successes: [],
      failures: [],
    };
  },
} as unknown as Config;

describe("--tag", () => {
  it.each(["Users", "users", "IDENTITY PROVIDERS"])(
    "takes %j, a part of the API in any case",
    async (tag) => {
      expect(await parseFlag(Mcp.flags.tag, tag, "tag")).toBe(tag);
    },
  );

  it.each([
    ["a name no part of the API has", "Nope"],
    ["a part that has only application operations", "Authentication Attempts"],
  ])("refuses %s, listing the parts that have tools", async (_, tag) => {
    const refusal = await rejectionOf(() => {
      return parseFlag(Mcp.flags.tag, tag, "tag");
    });

    expect(refusal).toBeInstanceOf(ZitadelError);
    expect(refusal).toMatchObject({
      code: "E_VALIDATION",
      message: `${tag} is no part of the API that has tools`,
      hint: expect.stringContaining("Users, Projects"),
    });
  });
});

describe("mcp", () => {
  describe("in JSON mode", () => {
    it("is refused, since stdout carries the protocol alone", async ({ dir }) => {
      const mcp = new Mcp(["--no-telemetry", "--cwd", dir, "--json"], config);

      const refusal = await rejectionOf(() => {
        return mcp.run();
      });

      expect(refusal).toBeInstanceOf(ZitadelError);
      expect(refusal).toMatchObject({
        code: "E_VALIDATION",
        message:
          "The mcp command writes only the Model Context Protocol to stdout, so it has no JSON envelope",
      });
    });
  });

  describe("with --allow-writes outside development", () => {
    it("is refused, naming the environment", async ({ dir }) => {
      const mcp = new Mcp(
        ["--no-telemetry", "--cwd", dir, "--env", "production", "--allow-writes"],
        config,
      );

      const refusal = await rejectionOf(() => {
        return mcp.run();
      });

      expect(refusal).toBeInstanceOf(ZitadelError);
      expect(refusal).toMatchObject({
        code: "E_VALIDATION",
        message: "--allow-writes serves the development environment only, and this is production",
      });
    });
  });
});
