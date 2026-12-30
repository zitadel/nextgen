import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { chooseLogin } from "../../src/logins";

describe("chooseLogin", () => {
  let dir: string;

  beforeEach(async () => {
    dir = await mkdtemp(join(tmpdir(), "checks-logins-"));
    await mkdir(join(dir, ".zitadel"));
  });

  afterEach(async () => {
    await rm(dir, { recursive: true, force: true });
  });

  it("walks the sign-in calls, and the pages of an app where checks.json names one", async () => {
    expect(await chooseLogin(dir)).toEqual({ kind: "calls" });

    const app = { command: "npm start", sign_in: "/in", sign_up: "/up", account: "/me" };
    await writeFile(join(dir, ".zitadel", "checks.json"), JSON.stringify({ app }));
    expect(await chooseLogin(dir)).toEqual({ kind: "app", app });
  });
});
