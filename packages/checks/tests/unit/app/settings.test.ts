import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { parseApp, readApp } from "../../../src/app/settings";
import { ConfigurationError } from "../../../src/configuration";
import { readPromises } from "../../../src/promises";

const app = { command: "npm start", sign_in: "/sign-in", sign_up: "/sign-up", account: "/account" };

describe("parseApp", () => {
  it("answers the app a checks.json names", () => {
    expect(parseApp(JSON.stringify({ app, promises: [] }))).toEqual(app);
  });

  it("lets an app go without a sign-up page", () => {
    const { sign_up: _, ...without } = app;
    expect(parseApp(JSON.stringify({ app: without }))).toEqual(without);
  });

  it("answers nothing when the file names none", () => {
    expect(parseApp(JSON.stringify({ promises: [] }))).toBeUndefined();
  });

  it.each([
    ["no object", "npm start", '"app" must be an object'],
    ["a list", [app], '"app" must be an object'],
    ["no command", { ...app, command: " " }, '"app" needs a "command" that starts the app'],
    [
      "no account page",
      { ...app, account: undefined },
      '"app" needs "account", a path on the app that starts with "/"',
    ],
    [
      "another site",
      { ...app, sign_in: "https://example.com/sign-in" },
      '"app" needs "sign_in", a path on the app that starts with "/"',
    ],
    [
      "another site without a scheme",
      { ...app, sign_up: "//example.com/sign-up" },
      '"app" needs "sign_up", a path on the app that starts with "/"',
    ],
    [
      "a key it does not know",
      { ...app, signup: "/join" },
      '"app" has no key "signup" (command, sign_in, sign_up, account)',
    ],
  ])("refuses %s", (_, given, problem) => {
    expect(() => parseApp(JSON.stringify({ app: given }))).toThrow(
      expect.objectContaining({ file: ".zitadel/checks.json", problem }),
    );
  });

  it("refuses a file that is not JSON", () => {
    expect(() => parseApp("{")).toThrow(ConfigurationError);
  });
});

describe("readApp", () => {
  let dir: string;

  beforeEach(async () => {
    dir = await mkdtemp(join(tmpdir(), "checks-app-"));
    await mkdir(join(dir, ".zitadel"));
  });

  afterEach(async () => {
    await rm(dir, { recursive: true, force: true });
  });

  it("answers nothing without a checks.json", async () => {
    await expect(readApp(dir)).resolves.toBeUndefined();
  });

  it("shares the file with the promises", async () => {
    await writeFile(join(dir, ".zitadel/checks.json"), JSON.stringify({ app }));

    await expect(readApp(dir)).resolves.toEqual(app);
    await expect(readPromises(dir)).resolves.toEqual([]);
  });
});
