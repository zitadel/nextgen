import { cp, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";

import { base, promised, scenarios } from "../../examples/checks/scenarios";
import { AppError, listChecks, runChecks, type CheckReport } from "../../src/checks/index";
import { runCli } from "../../src/cli";
import { bootLocalServer } from "../../src/lifecycle";

const serverBinary = process.env.ZITADEL_SERVER_BINARY;

/** An app that draws its own login, and leaves in the mistake `BREAK` names. */
const program = join(import.meta.dirname, "../../examples/checks/app.mjs");
const appWith = (mistake = "") => ({
  command: `${JSON.stringify(process.execPath)} ${JSON.stringify(program)} ${mistake}`,
  sign_in: "/sign-in",
  sign_up: "/sign-up",
  account: "/account",
});

// The checks of checks.test.ts, walked through an app's own pages in a
// browser. Run via `turbo run test:integration --filter=@zitadel/testing`,
// which installs Chromium.
describe.skipIf(!serverBinary)("login outcome checks of an app's own login (real instance)", () => {
  let server: Awaited<ReturnType<typeof bootLocalServer>>;
  const folders: string[] = [];

  beforeAll(async () => {
    server = await bootLocalServer();
  });

  afterAll(async () => {
    await server?.stop();
    for (const dir of folders) {
      await rm(dir, { recursive: true, force: true });
    }
  });

  async function copyOfBase(): Promise<string> {
    const dir = await mkdtemp(join(tmpdir(), "app-checks-test-"));
    folders.push(dir);
    await cp(base, dir, { recursive: true });
    return dir;
  }

  /** A scenario's configurations before and after, with the app named beside what it promises. */
  async function prepare(id: string, app: ReturnType<typeof appWith>) {
    const scenario = [...scenarios, ...promised].find((candidate) => candidate.id === id);
    const [configDir, baselineDir] = [await copyOfBase(), await copyOfBase()];
    await scenario?.before?.(baselineDir);
    await scenario?.edit(configDir);
    const file = join(configDir, ".zitadel/checks.json");
    const promises = JSON.parse(await readFile(file, "utf8").catch(() => "{}")) as object;
    await writeFile(file, JSON.stringify({ ...promises, app }));
    return { configDir, baselineDir };
  }

  const failed = ({ results }: CheckReport) =>
    results.filter(({ status }) => status !== "passed").map(({ id }) => id);

  it.each([
    { id: "2a", change: "a second factor, with a passkey to create" },
    { id: "3a", change: "a new required field and a box to tick" },
    { id: "22a", change: "sign-up closed, as promised" },
  ])("passes when the app copes with the change: $change", async ({ id }) => {
    const dirs = await prepare(id, appWith());

    const report = await runChecks({ ...dirs, baseUrl: server.baseUrl });

    expect(failed(report)).toEqual([]);
    expect(report).toMatchObject({ verdict: "passed", login: "app" });
    // What a run lists beforehand is what it checked.
    const listed = (await listChecks(dirs)).map((check) => check.id);
    expect(listed).toEqual(expect.arrayContaining(report.results.map((result) => result.id)));
  });

  it.each([
    {
      mistake: "forgets",
      does: "loses the session",
      id: "same",
      fails: "signup:password",
      says: 'Zitadel signed this person in, and "/account" does not show their email address',
    },
    {
      mistake: "trusts",
      does: "asks for no proof",
      id: "same",
      fails: "profile:password",
      says: "Zitadel has no session for them",
    },
    {
      mistake: "early",
      does: "lets people in before their second factor",
      id: "2a",
      fails: "mfa",
      says: "the app let someone in",
    },
    {
      mistake: "silent",
      does: "says nothing about a refusal",
      id: "2b",
      fails: "profile:password",
      says: "did not react to what the person did",
    },
    {
      mistake: "crashes",
      does: "has no page for a refusal",
      id: "2b",
      fails: "profile:password",
      says: 'printed "unhandled: error.unmet_authentication_requirements"',
    },
  ])("catches an app that $does", async ({ mistake, id, fails, says }) => {
    const { configDir } = await prepare(id, appWith(mistake));

    const report = await runChecks({ configDir, baseUrl: server.baseUrl });

    expect(report.verdict).toBe("failed");
    const result = report.results.find((candidate) => candidate.id === fails);
    expect(result).toMatchObject({ status: "failed", explanation: expect.stringContaining(says) });
    expect(result?.suggestedFix).toBeTruthy();
  });

  it("runs nothing when the app does not start, and says what it printed", async () => {
    const { configDir } = await prepare("same", { ...appWith(), command: "node no-such-app.mjs" });

    const failure = await runChecks({ configDir, baseUrl: server.baseUrl }).catch(
      (error: unknown) => error,
    );

    expect(failure).toBeInstanceOf(AppError);
    expect((failure as AppError).message).toContain("Cannot find module");
  });

  it("is what `zitadel check` runs for the same folder", async () => {
    const { configDir } = await prepare("same", appWith());

    const result = await runCli({
      args: ["check", "--cwd", configDir, "--json"],
      env: { ZITADEL_TELEMETRY: "0" },
    });

    expect(result.exitCode, result.stdout || result.stderr).toBe(0);
    expect(JSON.parse(result.stdout)).toMatchObject({ data: { verdict: "passed", login: "app" } });
  });
});
