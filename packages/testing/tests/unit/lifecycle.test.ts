import { access, mkdtemp, readFile } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { describe, expect, it } from "vitest";

import { bootLocalServer, stopLocalServerSync } from "../../src/lifecycle";
import { getFreePort } from "../../src/ports";
import { fakeServerBin } from "./helpers/fake-server";

const exists = (path: string) =>
  access(path).then(
    () => true,
    () => false,
  );

// After a stop that blocks the event loop, a child that exited is reaped on a
// later tick of it.
const tick = () => new Promise((resolve) => setTimeout(resolve, 100));

const alive = (pid: number) => {
  try {
    process.kill(pid, 0);
    return true;
  } catch {
    return false;
  }
};

describe("bootLocalServer", () => {
  it("runs the server binary on loopback with its state in the dir", async () => {
    const fake = await fakeServerBin();
    const port = await getFreePort();
    const server = await bootLocalServer({ serverBinary: fake.binPath, port });

    expect(server.baseUrl).toBe(`http://localhost:${port}`);
    expect(server.runtime.port).toBe(port);
    expect(alive(server.runtime.pid)).toBe(true);
    expect(server.runtime.logPath).toBe(join(server.runtime.dir, "server.log"));
    const [env] = await fake.starts();
    expect(env).toMatchObject({
      NEXTGEN_SERVER_ADDRESS: `127.0.0.1:${port}`,
      NEXTGEN_SERVER_DATA_DIR: join(server.runtime.dir, "nextgen-data"),
      NEXTGEN_SERVER_PUBLIC_BASE: `http://localhost:${port}`,
      NEXTGEN_HTTPCLIENT_ALLOW_LIST: "localhost,127.0.0.0/8,::1/128",
    });

    await server.stop();
    expect(alive(server.runtime.pid)).toBe(false);
  });

  it("retries on a fresh port when another process took the one it picked", async () => {
    const fake = await fakeServerBin({ portInUseBeforeSuccess: 2 });
    const server = await bootLocalServer({ serverBinary: fake.binPath });

    expect(await fake.starts()).toHaveLength(3);
    await server.stop();
  });

  it("does not retry a port that was asked for", async () => {
    const fake = await fakeServerBin({ portInUseBeforeSuccess: 1 });
    await expect(
      bootLocalServer({ serverBinary: fake.binPath, port: await getFreePort() }),
    ).rejects.toThrow(/address already in use/);
    expect(await fake.starts()).toHaveLength(1);
  });

  it("does not take another process answering on its port for its server", async () => {
    const port = await getFreePort();
    const other = createServer((_req, res) => {
      res.end();
    });
    await new Promise<void>((resolve) => other.listen(port, "127.0.0.1", resolve));
    try {
      const fake = await fakeServerBin({ portInUseBeforeSuccess: 1, delayMs: 1000 });
      await expect(bootLocalServer({ serverBinary: fake.binPath, port })).rejects.toThrow(
        /exited before it was ready/,
      );
    } finally {
      await new Promise((resolve) => other.close(resolve));
    }
  });

  it("retries on the bind failure of the attempt itself, not an earlier one", async () => {
    const fake = await fakeServerBin({ portInUseBeforeSuccess: 1 });
    const dir = await mkdtemp(join(tmpdir(), "zitadel-testing-log-"));
    await expect(
      bootLocalServer({ serverBinary: fake.binPath, dir, port: await getFreePort() }),
    ).rejects.toThrow(/address already in use/);

    const failing = await fakeServerBin({ exitCode: 1 });
    const error = (await bootLocalServer({ serverBinary: failing.binPath, dir }).then(
      () => new Error("booted"),
      (e: unknown) => e as Error,
    )) as Error;
    expect(error.message).toContain("boom: migration failed");
    expect(error.message).not.toContain("address already in use");
    expect(await failing.starts()).toHaveLength(1);
  });

  it("keeps the state dir and shows the log when the server exits", async () => {
    const fake = await fakeServerBin({ exitCode: 1 });
    const error = (await bootLocalServer({ serverBinary: fake.binPath }).then(
      () => new Error("booted"),
      (e: unknown) => e as Error,
    )) as Error;

    expect(error.message).toContain("exited before it was ready");
    expect(error.message).toContain("boom: migration failed");
    const dir = /state dir kept for inspection: (.+)$/m.exec(error.message)?.[1];
    expect(dir && (await exists(dir))).toBe(true);
  });

  it("removes the owned temp dir on stop, unless keep is set", async () => {
    const fake = await fakeServerBin();
    const owned = await bootLocalServer({ serverBinary: fake.binPath });
    await owned.stop();
    expect(await exists(owned.runtime.dir)).toBe(false);

    const kept = await bootLocalServer({ serverBinary: fake.binPath, keep: true });
    await kept.stop();
    expect(await exists(kept.runtime.dir)).toBe(true);
  });

  it("never removes a caller-provided dir", async () => {
    const fake = await fakeServerBin();
    const dir = await mkdtemp(join(tmpdir(), "zitadel-testing-caller-"));
    const server = await bootLocalServer({ serverBinary: fake.binPath, dir });
    await server.stop();

    expect(await exists(dir)).toBe(true);
    expect(await readFile(join(dir, "server.pid"), "utf8")).toBe(String(server.runtime.pid));
  });

  it("shares one stop across concurrent calls", async () => {
    const fake = await fakeServerBin();
    const server = await bootLocalServer({ serverBinary: fake.binPath });

    await Promise.all([server.stop(), server.stop()]);
    await server.stop();
    expect(alive(server.runtime.pid)).toBe(false);
  });

  it("stops a server that ignores SIGTERM", { timeout: 20_000 }, async () => {
    const fake = await fakeServerBin({ ignoreTerm: true });
    const server = await bootLocalServer({ serverBinary: fake.binPath });

    await server.stop();
    expect(alive(server.runtime.pid)).toBe(false);
  });

  it("resolves stop once the server is reaped, also when the loop was busy as it exited", async () => {
    const fake = await fakeServerBin();
    const dir = await mkdtemp(join(tmpdir(), "zitadel-testing-reap-"));
    const server = await bootLocalServer({ serverBinary: fake.binPath, dir });

    const stopped = server.stop();
    // Keep the loop busy in its check phase while the server exits. Its next
    // turn runs the stop's poll timer before it polls for the exit, so the
    // timer sees the server as a zombie: exited, not reaped yet.
    await new Promise<void>((resolve) =>
      setImmediate(() => {
        const until = Date.now() + 300;
        while (Date.now() < until) {
          // Busy.
        }
        resolve();
      }),
    );
    await stopped;
    expect(alive(server.runtime.pid)).toBe(false);
  });
});

describe("stopLocalServerSync", () => {
  it("stops the server a boot left in the dir, and removes the dir it owns", async () => {
    const fake = await fakeServerBin();
    const server = await bootLocalServer({ serverBinary: fake.binPath, keep: true });

    stopLocalServerSync(server.runtime.dir);
    await tick();
    expect(alive(server.runtime.pid)).toBe(false);
    expect(await exists(server.runtime.dir)).toBe(false);
  });
});
