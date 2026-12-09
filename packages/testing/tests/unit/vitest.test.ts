import { existsSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { setupServer } from "msw/node";
import { afterAll, afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import type { TestProject } from "vitest/node";

import type { InstanceHandle } from "../../src/types";
import { injectZitadel, zitadelGlobalSetup } from "../../src/vitest";
import { bootstrapHandlers } from "./helpers/bootstrap-api";
import { fakeServerBin, type FakeServer } from "./helpers/fake-server";

// The entry's reader goes through Vitest's own inject(); stand in for the
// worker side of provide/inject so a test can play both halves of a run.
const provided = vi.hoisted(() => new Map<string, unknown>());
vi.mock("vitest", async (importOriginal) => ({
  ...(await importOriginal<typeof import("vitest")>()),
  inject: (key: string) => provided.get(key),
}));

// A fixed port keeps msw handlers exact; msw answers the fake server's /readyz.
const PORT = 18096;
const BASE = `http://localhost:${PORT}`;

const server = setupServer(...bootstrapHandlers(BASE));

beforeAll(() => server.listen({ onUnhandledRequest: "error" }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());
beforeEach(() => provided.clear());

/** The slice of a TestProject the global setup touches. */
function fakeProject(): TestProject {
  return {
    provide: (key: string, value: unknown) => provided.set(key, value),
  } as unknown as TestProject;
}

/** The state dir the fake server was started with, read synchronously. */
function startedDir(fake: FakeServer): string {
  const line = readFileSync(join(dirname(fake.binPath), "starts.jsonl"), "utf8")
    .trim()
    .split("\n")[0]!;
  return dirname((JSON.parse(line) as Record<string, string>).NEXTGEN_SERVER_DATA_DIR!);
}

/** The pid of the server started in dir. */
function startedPid(dir: string): number {
  return Number(readFileSync(join(dir, "server.pid"), "utf8"));
}

/** Whether a process is running, asked of the real process.kill. */
const realKill = process.kill.bind(process);
function alive(pid: number): boolean {
  try {
    realKill(pid, 0);
    return true;
  } catch {
    return false;
  }
}

describe("zitadelGlobalSetup", () => {
  it("boots one instance, provides its handle, and stops it on teardown", async () => {
    const fake = await fakeServerBin();
    const teardown = await zitadelGlobalSetup({
      serverBinary: fake.binPath,
      port: PORT,
      appOrigins: ["http://localhost:3002"],
    })(fakeProject());

    // Exactly one value crosses to the workers, and it is the plain handle.
    expect(provided.size).toBe(1);
    const [handle] = [...provided.values()] as InstanceHandle[];
    expect(handle).toEqual({
      baseUrl: BASE,
      projectId: "proj_1",
      projectSecret: "secret_1",
      schemaId: "sch_1",
      previewSecret: "preview_1",
      appOrigin: "http://localhost:3002",
    });
    expect(JSON.parse(JSON.stringify(handle))).toEqual(handle);

    expect(await fake.starts()).toHaveLength(1);
    const pid = startedPid(startedDir(fake));
    expect(alive(pid)).toBe(true);

    await teardown();
    // A child that exited is reaped on a later tick of the event loop.
    await new Promise((resolve) => setTimeout(resolve, 100));
    expect(alive(pid)).toBe(false);
  });

  describe.each(["SIGINT", "SIGTERM"] as const)("on %s", (signal) => {
    // Run with only the listeners a test installs, and keep process.kill from
    // delivering a real signal to the test worker.
    let saved: NodeJS.SignalsListener[];
    // process.kill is mocked, so no stop ends a fake: afterEach does.
    const fakes: FakeServer[] = [];
    const started: number[] = [];
    let kill: ReturnType<typeof vi.spyOn>;
    beforeEach(() => {
      saved = process.listeners(signal);
      process.removeAllListeners(signal);
      // Signal 0 answers "gone", so the sync stop does not wait out its grace.
      kill = vi.spyOn(process, "kill").mockImplementation((_pid, sig) => {
        if (sig === 0) {
          throw Object.assign(new Error("ESRCH"), { code: "ESRCH" });
        }
        return true;
      });
    });
    afterEach(() => {
      kill.mockRestore();
      for (const fake of fakes.splice(0)) {
        for (const line of readFileSync(join(dirname(fake.binPath), "starts.jsonl"), "utf8")
          .trim()
          .split("\n")) {
          started.push(Number((JSON.parse(line) as Record<string, string>).PID));
        }
      }
      for (const pid of started.splice(0)) {
        try {
          realKill(pid, "SIGKILL");
        } catch {
          // Gone already.
        }
      }
      process.removeAllListeners(signal);
      for (const listener of saved) {
        process.on(signal, listener);
      }
    });

    it("stops the instance before the handler returns and removes its dir", async () => {
      const fake = await fakeServerBin();
      fakes.push(fake);
      await zitadelGlobalSetup({ serverBinary: fake.binPath, port: PORT })(fakeProject());
      const dir = startedDir(fake);
      const pid = startedPid(dir);
      started.push(pid);
      expect(existsSync(dir)).toBe(true);

      process.emit(signal, signal);

      // No await in between: Vitest exits a tick after the signal.
      expect(kill).toHaveBeenCalledWith(process.platform === "win32" ? pid : -pid, "SIGTERM");
      expect(existsSync(dir)).toBe(false);
      expect(process.listenerCount(signal)).toBe(0);
    });

    it("re-raises the signal when nothing else ends the process", async () => {
      const fake = await fakeServerBin();
      fakes.push(fake);
      await zitadelGlobalSetup({ serverBinary: fake.binPath, port: PORT })(fakeProject());
      started.push(startedPid(startedDir(fake)));

      process.emit(signal, signal);

      expect(kill).toHaveBeenCalledWith(process.pid, signal);
    });

    it("leaves the exit to the runner's own handler", async () => {
      const runnerExit = vi.fn();
      process.on(signal, runnerExit);
      const fake = await fakeServerBin();
      fakes.push(fake);
      await zitadelGlobalSetup({ serverBinary: fake.binPath, port: PORT })(fakeProject());
      const pid = startedPid(startedDir(fake));
      started.push(pid);

      process.emit(signal, signal);

      expect(runnerExit).toHaveBeenCalledOnce();
      expect(kill).not.toHaveBeenCalledWith(process.pid, signal);
      expect(kill).toHaveBeenCalledWith(process.platform === "win32" ? pid : -pid, "SIGTERM");
    });

    it("drops its handler on teardown", async () => {
      const fake = await fakeServerBin();
      fakes.push(fake);
      const teardown = await zitadelGlobalSetup({ serverBinary: fake.binPath, port: PORT })(
        fakeProject(),
      );
      expect(process.listenerCount(signal)).toBe(1);

      await teardown();

      expect(process.listenerCount(signal)).toBe(0);
    });
  });
});

describe("injectZitadel", () => {
  it("connects to the handle the global setup provided", async () => {
    const fake = await fakeServerBin();
    const teardown = await zitadelGlobalSetup({ serverBinary: fake.binPath, port: PORT })(
      fakeProject(),
    );
    try {
      const zitadel = injectZitadel();
      expect(zitadel.handle).toEqual([...provided.values()][0]);
      expect(typeof zitadel.seedUser).toBe("function");
      expect(typeof zitadel.seedSession).toBe("function");
      expect(zitadel.identity().email).toMatch(/@/);
    } finally {
      await teardown();
    }
  });

  it("names the missing global setup when nothing was provided", () => {
    expect(() => injectZitadel()).toThrow(/zitadelGlobalSetup\(\).*test\.globalSetup/s);
  });
});
