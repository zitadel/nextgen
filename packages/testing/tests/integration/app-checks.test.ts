import { readFile, writeFile } from "node:fs/promises";
import { join, relative } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";

import {
  all,
  NO_SELF_REGISTRATION,
  scenarioDirs,
  unchanged,
} from "../../examples/checks/scenarios";
import { AppError, listChecks, runChecks, type CheckReport } from "../../src/checks/index";
import { runCli } from "../../src/cli";
import { bootLocalServer } from "../../src/lifecycle";

const serverBinary = process.env.ZITADEL_SERVER_BINARY;

/** An app that draws its own login, and leaves in the mistake it is started with. */
const program = join(import.meta.dirname, "../../examples/checks/app.mjs");
const appWith = (mistake = "") => ({
  command: `${JSON.stringify(process.execPath)} ${JSON.stringify(program)} ${mistake}`,
  sign_in: "/sign-in",
  sign_up: "/sign-up",
  account: "/account",
});

// The checks of checks.test.ts, walked through an app's own pages in a
// browser. Run via `turbo run test:integration --filter=@zitadel/testing`,
// which installs Chromium. The tests go side by side: each has a project and an
// app of its own, and spends most of its time waiting for a page to settle, so
// one after another they were the last thing CI waited for.
describe.skipIf(!serverBinary)("checks of an app's own login (real)", { concurrent: true }, () => {
  let server: Awaited<ReturnType<typeof bootLocalServer>>;
  const folders: { remove(): Promise<void> }[] = [];

  beforeAll(async () => {
    server = await bootLocalServer();
  });

  afterAll(async () => {
    await server?.stop();
    await Promise.all(folders.map((folder) => folder.remove()));
  });

  /** A scenario's configurations before and after, with the app named beside what it promises. */
  async function prepare(
    id: string,
    app: Partial<ReturnType<typeof appWith>>,
    more: { promises?: object[] } = {},
  ) {
    const scenario = [unchanged, ...all].find((candidate) => candidate.id === id);
    if (!scenario) {
      throw new Error(`no scenario ${id}`);
    }
    const { configDir, baselineDir, remove } = await scenarioDirs(scenario, async (dir) => {
      const file = join(dir, ".zitadel/checks.json");
      const promises = JSON.parse(await readFile(file, "utf8").catch(() => "{}")) as object;
      await writeFile(file, JSON.stringify({ ...promises, ...more, app }));
    });
    folders.push({ remove });
    return { configDir, baselineDir };
  }

  const failed = ({ results }: CheckReport) =>
    results.filter(({ status }) => status !== "passed").map(({ id }) => id);

  it.each([
    { id: "2a", change: "a second factor, with a passkey to create" },
    { id: "3a", change: "a new required field and a box to tick" },
    { id: "22a", change: "sign-up closed, as promised" },
  ])("passes when the app copes with the change: $change", async ({ id }) => {
    const { configDir, baselineDir } = await prepare(id, appWith());
    // Read from where the tests run, as `configDir: "."` is.
    const dirs = {
      configDir: relative(process.cwd(), configDir),
      baselineDir: baselineDir && relative(process.cwd(), baselineDir),
    };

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

  it.each<{
    id: string;
    app: Partial<ReturnType<typeof appWith>>;
    /** The one way to sign up the promise is about. */
    way?: string;
    how?: string;
    status: string;
    says: string;
  }>([
    {
      id: "same",
      app: appWith("forgets"),
      how: "the app loses the session of whoever signs up",
      status: "failed",
      says: "Zitadel signed them in, and only the app kept them out",
    },
    {
      id: "same",
      app: { ...appWith(), sign_up: undefined },
      how: "the sign-in still links to a sign-up",
      status: "failed",
      says: "got in by the link to sign up on the sign-in",
    },
    {
      id: "22a",
      app: appWith("busy"),
      how: "the app had enough requests",
      status: "unverified",
      says: "answered 429 on /sign-up",
    },
    ...[
      ["loading", "its page never finishes loading"],
      ["failing", "its page only says that something went wrong"],
      ["missing", "its page is not there"],
    ].map(([mistake, how]) => ({
      id: "22a",
      app: appWith(mistake),
      how,
      status: "unverified",
      says: "does not say that sign-up is closed",
    })),
    ...[
      ["unavailable", "its form only says that the service is unavailable"],
      ["mails", "its form sends people to their email"],
    ].map(([mistake, how]) => ({
      id: "same",
      app: appWith(mistake),
      way: "password",
      how,
      status: "unverified",
      says: "for a reason that does not say they may not",
    })),
    {
      id: "16",
      app: appWith("halfway"),
      how: "it takes no passwords and still takes passkeys",
      status: "failed",
      says: "signup:passkey: got in",
    },
  ])("does not take sign-up for closed because $how", async ({ id, app, way, status, says }) => {
    const { configDir } = await prepare(id, app, {
      promises: [{ ...NO_SELF_REGISTRATION, with: way }],
    });

    const report = await runChecks({ configDir, baseUrl: server.baseUrl });

    const promise = report.results.find(({ id }) => id === "promise:no-self-registration");
    expect(promise).toMatchObject({ status, reason: expect.stringContaining(says) });
    expect(report.verdict).not.toBe("passed");
  });

  it("does not take somebody for turned away whom Zitadel signed in", async () => {
    const { configDir } = await prepare("same", appWith("disowns"), {
      promises: [{ name: "no-passwords", who: "password", ends: "refused" }],
    });

    const report = await runChecks({ configDir, baseUrl: server.baseUrl });

    expect(report.results.find(({ id }) => id === "promise:no-passwords")).toMatchObject({
      status: "failed",
      reason: expect.stringContaining("Zitadel signed them in"),
    });
    expect(report.verdict).toBe("failed");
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
