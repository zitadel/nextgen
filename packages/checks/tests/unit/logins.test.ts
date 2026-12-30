import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { afterEach, describe, expect, it } from "vitest";

import { chooseLogin } from "../../src/logins";

const folders: string[] = [];

afterEach(async () => {
  await Promise.all(folders.splice(0).map((dir) => rm(dir, { recursive: true, force: true })));
});

const app = { command: "npm start", sign_in: "/in", sign_up: "/up", account: "/me" };

/** A folder whose `.zitadel/` holds these files. */
async function holding(files: Record<string, unknown> = {}): Promise<string> {
  const dir = await mkdtemp(join(tmpdir(), "checks-logins-"));
  folders.push(dir);
  await mkdir(join(dir, ".zitadel", "flows"), { recursive: true });
  for (const [file, content] of Object.entries(files)) {
    await writeFile(join(dir, ".zitadel", file), JSON.stringify(content));
  }
  return dir;
}

describe("chooseLogin", () => {
  const flow = { "flows/login.json": {} };

  it("walks the stored flow where there is one, and the sign-in calls where there is none", async () => {
    expect(await chooseLogin({ configDir: await holding(flow) })).toEqual({ kind: "flow" });
    expect(await chooseLogin({ configDir: await holding() })).toEqual({ kind: "calls" });
  });

  it("holds a change that deletes the last flow to the login that was served from it", async () => {
    const chosen = await chooseLogin({
      configDir: await holding(),
      baselineDir: await holding(flow),
    });

    expect(chosen).toEqual({ kind: "flow" });
  });

  it("walks the app that checks.json names, whatever flow is stored beside it", async () => {
    const chosen = await chooseLogin({
      configDir: await holding({ ...flow, "checks.json": { app } }),
    });

    expect(chosen).toMatchObject({ kind: "app", app: { command: "npm start" } });
  });

  it("walks the login a caller asks for, and still reads checks.json", async () => {
    const configDir = await holding({ ...flow, "checks.json": { app } });
    expect(await chooseLogin({ configDir, login: "calls" })).toEqual({ kind: "calls" });

    const broken = await holding({ "checks.json": { app: { command: 1 } } });
    await expect(chooseLogin({ configDir: broken, login: "calls" })).rejects.toThrow("checks.json");
  });
});
