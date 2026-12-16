import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { ConfigurationError, fromBaseline, readJson } from "../../src/configuration";

describe("readJson", () => {
  let dir: string;

  beforeEach(async () => {
    dir = await mkdtemp(join(tmpdir(), "login-checks-configuration-"));
    await mkdir(join(dir, ".zitadel", "flows"), { recursive: true });
  });

  afterEach(async () => {
    await rm(dir, { recursive: true, force: true });
  });

  it("answers what the file holds", async () => {
    await writeFile(join(dir, ".zitadel", "flows", "login.json"), '{"steps":[]}');

    await expect(readJson(dir, ".zitadel/flows/login.json")).resolves.toEqual({ steps: [] });
  });

  it("refuses a file that is not JSON, naming it from the folder that holds .zitadel", async () => {
    await writeFile(join(dir, ".zitadel", "flows", "login.json"), '{"steps":[}');

    const refusal = await readJson(dir, ".zitadel/flows/login.json").catch((error: unknown) => {
      return error;
    });

    expect(refusal).toBeInstanceOf(ConfigurationError);
    expect(refusal).toMatchObject({
      file: ".zitadel/flows/login.json",
      problem: expect.stringMatching(/^not valid JSON \(.+\)$/),
      side: "change",
    });
  });
});

describe("fromBaseline", () => {
  it("says a file that cannot be read belongs to the configuration before the change", async () => {
    const unreadable = Promise.reject(new ConfigurationError(".zitadel/checks.json", "is empty"));

    const refusal = await fromBaseline(unreadable).catch((error: unknown) => {
      return error;
    });

    expect(refusal).toBeInstanceOf(ConfigurationError);
    expect(refusal).toMatchObject({
      file: ".zitadel/checks.json",
      problem: "is empty",
      side: "baseline",
      message: ".zitadel/checks.json: is empty",
    });
  });

  it("passes on any other failure as it came", async () => {
    const failure = new Error("the disk is gone");

    await expect(fromBaseline(Promise.reject(failure))).rejects.toBe(failure);
  });

  it("answers what was read", async () => {
    await expect(fromBaseline(Promise.resolve(["a promise"]))).resolves.toEqual(["a promise"]);
  });
});
