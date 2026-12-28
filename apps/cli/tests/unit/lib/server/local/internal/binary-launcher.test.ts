import { execFileSync, spawn } from "node:child_process";
import { appendFileSync, existsSync, readFileSync } from "node:fs";
import { once } from "node:events";
import { appendFile, link, mkdir, rm, stat, symlink, writeFile } from "node:fs/promises";
import { join } from "node:path";

import { execa } from "execa";
import { afterEach, describe, expect, vi } from "vitest";

import { AppendedLog, BinaryLauncher } from "@/lib/server/local/internal/binary-launcher";
import { launched } from "@/lib/server/local/internal/lifecycle";
import { ManualClock } from "@tests/fixtures/clock";
import type { Daemons } from "@tests/fixtures/daemon";
import { it } from "@tests/fixtures";
import { aBinaryRecord } from "@tests/helpers/runtime-record";
import { rejectionOf } from "@tests/helpers/thrown-value";

const resolver = vi.hoisted(() => ({ missing: false }));

vi.mock("@zitadel/server/binary", () => ({
  resolveServerBinary: () => {
    if (resolver.missing) {
      throw new Error("Missing Zitadel server binary at /nowhere/nextgen.");
    }
    return "/resolved/by/server-package/nextgen";
  },
  serverBinaryPath: () => "/resolved/by/server-package/nextgen",
}));

vi.mock("node:child_process", async (importOriginal) => {
  const actual = await importOriginal<typeof import("node:child_process")>();
  const { EventEmitter } = await import("node:events");
  const child = () => {
    const spawned = Object.assign(new EventEmitter(), { pid: 4242, unref: () => undefined });
    queueMicrotask(() => spawned.emit("spawn"));
    return spawned;
  };
  return { ...actual, spawn: vi.fn(child) };
});

describe("local server binary helpers", () => {
  afterEach(() => {
    // `clearAllMocks` resets the `spawn` mock's call history between tests. Under
    // Vitest 4 `restoreAllMocks` only restores `spyOn` spies and no longer clears
    // a `vi.fn()` module mock's `.mock.calls`, so without this a later test reads
    // an earlier test's `spawn.mock.calls[0]`.
    vi.clearAllMocks();
  });

  it("spawns the server with the address, data dir, and public base env", async ({ dir }) => {
    vi.stubEnv("ZITADEL_SERVER_BINARY", "/tmp/fake-nextgen-server");

    const runtime = await new BinaryLauncher({
      cliVersion: "0.0.0-test",
      dataDir: join(dir, "data"),
      logPath: join(dir, "logs", "server.log"),
    }).launch({ port: 8091, serverUrl: "http://localhost:8091" });

    const [command, args, options] = vi.mocked(spawn).mock.calls[0] as unknown as [
      string,
      string[],
      { env: NodeJS.ProcessEnv },
    ];
    expect(command).toBe("/tmp/fake-nextgen-server");
    expect(args).toEqual(["--migrate"]);
    expect(runtime.command).toBe("/tmp/fake-nextgen-server --migrate");
    expect(options.env.NEXTGEN_SERVER_ADDRESS).toBe("127.0.0.1:8091");
    expect(options.env.NEXTGEN_SERVER_PUBLIC_BASE).toBe("http://localhost:8091");
    expect(runtime.env).toEqual({ injected: [] });
  });

  it("starts a sealed server on its own database and address, whatever the shell names", async ({
    dir,
  }) => {
    vi.stubEnv("ZITADEL_SERVER_BINARY", "/tmp/fake-nextgen-server");
    vi.stubEnv("NEXTGEN_DATABASE_SQLITE", join(dir, "developer.db"));
    vi.stubEnv("NEXTGEN_DATABASE_POSTGRES", "postgres://developer@localhost/zitadel");
    vi.stubEnv("nextgen_server_console_enabled", "true");
    vi.stubEnv("TLS_CERT_FILE", join(dir, "cert.pem"));
    vi.stubEnv("TLS_KEY_FILE", join(dir, "key.pem"));
    vi.stubEnv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://collector.example.com");
    vi.stubEnv("TMPDIR", dir);
    const dataDir = join(dir, "data");

    await new BinaryLauncher({
      cliVersion: "0.0.0-test",
      dataDir,
      logPath: join(dir, "logs", "server.log"),
      env: { injected: ["NEXTGEN_DATABASE_SQLITE"], values: { NEXTGEN_DATABASE_SQLITE: "x" } },
      sealed: true,
    }).launch({ port: 8091, serverUrl: "http://localhost:8091" });

    const [, args, options] = vi.mocked(spawn).mock.calls[0] as unknown as [
      string,
      string[],
      { env: NodeJS.ProcessEnv; cwd?: string },
    ];
    const config = join(dataDir, "sealed-server.json");
    expect(args).toEqual(["--config", config, "--migrate"]);
    expect(options.cwd).toBe(dataDir);
    const system =
      /^(PATH|PATHEXT|HOME|USERPROFILE|(LOCAL)?APPDATA|TMPDIR|TE?MP|SYSTEM(ROOT|DRIVE)|WINDIR|TZ|SSL_CERT_(FILE|DIR))$/i;
    expect(
      Object.keys(options.env)
        .filter((name) => !system.test(name))
        .sort(),
    ).toEqual(["NEXTGEN_SERVER_ADDRESS", "NEXTGEN_SERVER_DATA_DIR", "NEXTGEN_SERVER_PUBLIC_BASE"]);
    expect(options.env.NEXTGEN_SERVER_ADDRESS).toBe("127.0.0.1:8091");
    expect(options.env.TMPDIR).toBe(dir);
    expect(JSON.parse(readFileSync(config, "utf8"))).toEqual({
      database: { sqlite: { path: join(dataDir, "zitadel.db") } },
      server: { console_enabled: false },
      httpclient: { allow_list: ["localhost", "127.0.0.0/8", "::1/128"] },
    });
  });

  it("binds the server to loopback only, so no other machine can reach it", async ({ dir }) => {
    vi.stubEnv("ZITADEL_SERVER_BINARY", "/tmp/fake-nextgen-server");

    await new BinaryLauncher({
      cliVersion: "0.0.0-test",
      dataDir: join(dir, "data"),
      logPath: join(dir, "logs", "server.log"),
    }).launch({ port: 8092, serverUrl: "http://localhost:8092" });

    const [, , options] = vi.mocked(spawn).mock.calls[0] ?? [];
    expect(options?.env?.NEXTGEN_SERVER_ADDRESS).toBe("127.0.0.1:8092");
  });

  it("passes resolved project variables through the child environment, never argv", async ({
    dir,
  }) => {
    vi.stubEnv("ZITADEL_SERVER_BINARY", "/tmp/fake-nextgen-server");

    const runtime = await new BinaryLauncher({
      cliVersion: "0.0.0-test",
      dataDir: join(dir, "data"),
      logPath: join(dir, "logs", "server.log"),
      env: {
        values: { GOOGLE_CLIENT_SECRET: "canary-secret" },
        injected: ["GOOGLE_CLIENT_SECRET"],
      },
    }).launch({ port: 8091, serverUrl: "http://localhost:8091" });

    const [command, args, options] = vi.mocked(spawn).mock.calls[0] as unknown as [
      string,
      string[],
      { env: NodeJS.ProcessEnv },
    ];
    expect(options.env.GOOGLE_CLIENT_SECRET).toBe("canary-secret");
    expect([command, ...args].join(" ")).not.toContain("canary-secret");
    expect(runtime.command).not.toContain("canary-secret");
    expect(runtime.env).toEqual({
      injected: ["GOOGLE_CLIENT_SECRET"],
    });
    expect(JSON.stringify(runtime)).not.toContain("canary-secret");
  });

  it("records an explicit source build version with a binary override", () => {
    expect(
      BinaryLauncher.command({
        ZITADEL_SERVER_BINARY: "/repo/dist/server/nextgen",
        ZITADEL_SERVER_BINARY_VERSION: "dev+abcdef123456",
      }),
    ).toEqual({
      command: "/repo/dist/server/nextgen",
      args: [],
      serverPackage: "@zitadel/server",
      serverVersion: "dev+abcdef123456",
    });
  });

  it("keeps the generic label for an unversioned user override", () => {
    expect(
      BinaryLauncher.command({ ZITADEL_SERVER_BINARY: "/tmp/custom-nextgen" }).serverVersion,
    ).toBe("override");
  });

  it("starts the binary the server package resolves, not its wrapper script", async ({ dir }) => {
    vi.stubEnv("ZITADEL_SERVER_BINARY", "");

    await new BinaryLauncher({
      cliVersion: "0.0.0-test",
      dataDir: join(dir, "data"),
      logPath: join(dir, "logs", "server.log"),
    }).launch({ port: 8091, serverUrl: "http://localhost:8091" });

    const [command, args] = vi.mocked(spawn).mock.calls[0] as unknown as [string, string[]];
    expect(command).toBe("/resolved/by/server-package/nextgen");
    expect(args).toEqual(["--migrate"]);
  });

  it("refuses a server log that is a link, so the server's output never lands in another file", async ({
    dir,
    other,
  }) => {
    vi.stubEnv("ZITADEL_SERVER_BINARY", "/tmp/fake-nextgen-server");
    await mkdir(join(dir, "logs"));
    await writeFile(join(other, "id_rsa"), "outside");
    await symlink(join(other, "id_rsa"), join(dir, "logs", "server.log"));

    const error = await rejectionOf(() => {
      return new BinaryLauncher({
        cliVersion: "0.0.0-test",
        dataDir: join(dir, "data"),
        logPath: join(dir, "logs", "server.log"),
      }).launch({ port: 8091, serverUrl: "http://localhost:8091" });
    });

    expect(error).toBeInstanceOf(Error);
    expect(error).toMatchObject({ code: "ELINK" });
    expect(readFileSync(join(other, "id_rsa"), "utf8")).toBe("outside");
  });

  it.skipIf(process.platform === "win32")(
    "refuses a server log that is a named pipe instead of waiting for a reader",
    async ({ dir }) => {
      vi.stubEnv("ZITADEL_SERVER_BINARY", "/tmp/fake-nextgen-server");
      await mkdir(join(dir, "logs"));
      await execa("mkfifo", [join(dir, "logs", "server.log")]);

      const error = await rejectionOf(() => {
        return new BinaryLauncher({
          cliVersion: "0.0.0-test",
          dataDir: join(dir, "data"),
          logPath: join(dir, "logs", "server.log"),
        }).launch({ port: 8091, serverUrl: "http://localhost:8091" });
      });

      expect(error).toMatchObject({ code: "ENOTFILE" });
    },
  );

  it.skipIf(process.platform === "win32")(
    "refuses a server log that has another name, so the server's output never lands in another file",
    async ({ dir, other }) => {
      vi.stubEnv("ZITADEL_SERVER_BINARY", "/tmp/fake-nextgen-server");
      await mkdir(join(dir, "logs"));
      await writeFile(join(other, "id_rsa"), "outside");
      await link(join(other, "id_rsa"), join(dir, "logs", "server.log"));

      const error = await rejectionOf(() => {
        return new BinaryLauncher({
          cliVersion: "0.0.0-test",
          dataDir: join(dir, "data"),
          logPath: join(dir, "logs", "server.log"),
        }).launch({ port: 8091, serverUrl: "http://localhost:8091" });
      });

      expect(error).toMatchObject({ code: "ENOTFILE" });
    },
  );

  it.skipIf(process.platform === "win32")(
    "makes an existing server log readable by its owner only",
    async ({ dir }) => {
      vi.stubEnv("ZITADEL_SERVER_BINARY", "/tmp/fake-nextgen-server");
      await mkdir(join(dir, "logs"));
      await writeFile(join(dir, "logs", "server.log"), "", { mode: 0o644 });

      await new BinaryLauncher({
        cliVersion: "0.0.0-test",
        dataDir: join(dir, "data"),
        logPath: join(dir, "logs", "server.log"),
      }).launch({ port: 8091, serverUrl: "http://localhost:8091" });

      expect((await stat(join(dir, "logs", "server.log"))).mode & 0o777).toBe(0o600);
    },
  );

  it("reports a server binary that cannot be run instead of crashing", async ({ dir }) => {
    const { EventEmitter } = await import("node:events");
    vi.mocked(spawn).mockImplementationOnce((() => {
      const failing = Object.assign(new EventEmitter(), { pid: undefined, unref: () => undefined });
      queueMicrotask(() => failing.emit("error", new Error("spawn /x/nextgen EACCES")));
      return failing;
    }) as never);
    vi.stubEnv("ZITADEL_SERVER_BINARY", "/x/nextgen");

    const launching = new BinaryLauncher({
      cliVersion: "0.0.0-test",
      dataDir: join(dir, "data"),
      logPath: join(dir, "logs", "server.log"),
    }).launch({ port: 8091, serverUrl: "http://localhost:8091" });

    await expect(launching).rejects.toMatchObject({
      code: "E_VALIDATION",
      kind: "cannot-launch",
    });
  });

  it("recognises its server when the process list cuts long commands short", async ({ daemon }) => {
    vi.stubEnv("COLUMNS", "40");
    const real = await vi.importActual<typeof import("node:child_process")>("node:child_process");
    const record = aBinaryRecord();
    const child = real.spawn(
      process.execPath,
      ["-e", "setTimeout(() => undefined, 30000)", `${"x".repeat(120)}/nextgen`],
      { stdio: "ignore", env: { ...process.env, NEXTGEN_SERVER_DATA_DIR: record.data_dir } },
    );
    daemon.adopt(child.pid ?? 0);

    await expect(
      new BinaryLauncher({ cliVersion: "0.0.0-test", dataDir: "/d", logPath: "/l" }).isAlive({
        ...record,
        pid: child.pid ?? 0,
      }),
    ).resolves.toBe(true);
  });

  it("says how to repair the install when the server binary cannot be found", async ({ dir }) => {
    vi.stubEnv("ZITADEL_SERVER_BINARY", "");
    resolver.missing = true;

    const launching = new BinaryLauncher({
      cliVersion: "0.0.0-test",
      dataDir: join(dir, "data"),
      logPath: join(dir, "logs", "server.log"),
    }).launch({ port: 8091, serverUrl: "http://localhost:8091" });

    await expect(launching).rejects.toMatchObject({
      code: "E_VALIDATION",
      kind: "package-missing",
    });
    resolver.missing = false;
  });

  it("trusts a launch that has only just returned, whatever the process list calls it", async ({
    daemon,
  }) => {
    const real = await vi.importActual<typeof import("node:child_process")>("node:child_process");
    const child = real.spawn("sleep", ["30"], { stdio: "ignore" });
    const launcher = new BinaryLauncher({ cliVersion: "0.0.0-test", dataDir: "/d", logPath: "/l" });
    daemon.adopt(child.pid ?? 0);
    const record = aBinaryRecord({ pid: child.pid ?? 0 });

    await expect(launcher.isLaunchedAlive(launched(record))).resolves.toBe(true);
    await expect(launcher.isAlive(record)).resolves.toBe(false);
  });

  describe("telling one directory's server from another's", () => {
    const real = () => vi.importActual<typeof import("node:child_process")>("node:child_process");
    const launcher = new BinaryLauncher({ cliVersion: "0.0.0-test", dataDir: "/d", logPath: "/l" });
    const recordFor = (pid: number, dataDir: string) => aBinaryRecord({ pid, data_dir: dataDir });

    /**
     * A process that runs the server program for a data directory. It is Node,
     * not `sleep`: macOS keeps the environment of its own programs out of `ps`,
     * and the environment is where the data directory is read.
     */
    async function aServerOf(dataDir: string, daemon: Daemons) {
      const child = (await real()).spawn(
        process.execPath,
        ["-e", "setTimeout(() => undefined, 30000)", "/opt/zitadel/nextgen"],
        { stdio: "ignore", env: { ...process.env, NEXTGEN_SERVER_DATA_DIR: dataDir } },
      );
      daemon.adopt(child.pid ?? 0);
      return child;
    }

    it("accepts the process that serves the record's data directory", async ({ daemon }) => {
      const child = await aServerOf("/projects/a/.zitadel/local/nextgen-data", daemon);

      await expect(
        launcher.isAlive(recordFor(child.pid ?? 0, "/projects/a/.zitadel/local/nextgen-data")),
      ).resolves.toBe(true);
    });

    it("refuses the process that serves another directory's data", async ({ daemon }) => {
      const child = await aServerOf("/projects/b/.zitadel/local/nextgen-data", daemon);

      await expect(
        launcher.isAlive(recordFor(child.pid ?? 0, "/projects/a/.zitadel/local/nextgen-data")),
      ).resolves.toBe(false);
    });

    /**
     * A process that is no server: it names no data directory in its environment.
     *
     * @param daemon - The fixture that owns the process.
     * @returns The running process.
     */
    async function anUnrelatedProcess(daemon: Daemons) {
      const child = (await real()).spawn(
        process.execPath,
        ["-e", "setTimeout(() => undefined, 30000)"],
        { stdio: "ignore" },
      );
      daemon.adopt(child.pid ?? 0);
      return child;
    }

    it("stops nothing for a record with no command, whatever process its pid names", async ({
      daemon,
    }) => {
      const child = await anUnrelatedProcess(daemon);
      const record = aBinaryRecord({ pid: child.pid ?? 0, command: "" });

      await expect(BinaryLauncher.stopRecord(record)).resolves.toEqual({
        pid: record.pid,
        status: "stale",
        target: "process",
      });
      expect(BinaryLauncher.isPidRunning(child.pid ?? 0)).toBe(true);
    });

    it("stops nothing whose environment does not name the record's data directory", async ({
      daemon,
    }) => {
      const child = await anUnrelatedProcess(daemon);
      const record = aBinaryRecord({ pid: child.pid ?? 0, command: process.execPath });

      await expect(BinaryLauncher.stopRecord(record)).resolves.toEqual({
        pid: record.pid,
        status: "stale",
        target: "process",
      });
      expect(BinaryLauncher.isPidRunning(child.pid ?? 0)).toBe(true);
    });

    it.skipIf(process.platform === "linux")(
      "refuses to stop a live process when the machine's processes cannot be listed",
      async ({ daemon, dir }) => {
        const child = await aServerOf("/projects/a/.zitadel/local/nextgen-data", daemon);
        vi.stubEnv("PATH", dir);

        const error = await rejectionOf(() => {
          return BinaryLauncher.stopRecord(
            recordFor(child.pid ?? 0, "/projects/a/.zitadel/local/nextgen-data"),
          );
        });

        expect(error).toMatchObject({ kind: "processes-unlistable" });
        expect(BinaryLauncher.isPidRunning(child.pid ?? 0)).toBe(true);
      },
    );

    it.skipIf(process.platform === "linux")(
      "counts a live process as running when the machine's processes cannot be listed",
      async ({ daemon, dir }) => {
        const child = await aServerOf("/projects/a/.zitadel/local/nextgen-data", daemon);
        vi.stubEnv("PATH", dir);

        await expect(
          launcher.isAlive(recordFor(child.pid ?? 0, "/projects/a/.zitadel/local/nextgen-data")),
        ).resolves.toBe(true);
      },
    );

    it("does not count a live process as known to be ours when the machine's processes cannot be listed", async ({
      daemon,
      dir,
    }) => {
      const child = await aServerOf("/projects/a/.zitadel/local/nextgen-data", daemon);
      vi.stubEnv("PATH", dir);

      await expect(
        BinaryLauncher.isRecordOurs(
          recordFor(child.pid ?? 0, "/projects/a/.zitadel/local/nextgen-data"),
        ),
      ).resolves.toBe(false);
    });

    it("stops a process it just launched when the machine's processes cannot be listed", async ({
      daemon,
      dir,
    }) => {
      const child = await aServerOf("/projects/a/.zitadel/local/nextgen-data", daemon);
      vi.stubEnv("PATH", dir);

      await launcher.terminateLaunched(
        launched(recordFor(child.pid ?? 0, "/projects/a/.zitadel/local/nextgen-data")),
      );

      expect(BinaryLauncher.isPidRunning(child.pid ?? 0)).toBe(false);
    });

    it("does not take a data directory that only starts like the record's for the same one", async ({
      daemon,
    }) => {
      const child = await aServerOf("/projects/a/.zitadel/local/nextgen-data-old", daemon);

      await expect(
        launcher.isAlive(recordFor(child.pid ?? 0, "/projects/a/.zitadel/local/nextgen-data")),
      ).resolves.toBe(false);
    });
  });

  it("signals the process group even when its leader is already dead", async () => {
    const signals: (string | number | undefined)[] = [];
    const kill = vi
      .spyOn(process, "kill")
      .mockImplementation((pid: number, signal?: string | number) => {
        if (pid === 12345) {
          throw errno("ESRCH");
        }
        signals.push(signal);
        if (signal === "SIGTERM") {
          return true;
        }
        if (!signals.includes("SIGTERM")) {
          return true;
        }
        throw errno("ESRCH");
      });

    await expect(BinaryLauncher.stopPid(12345)).resolves.toMatchObject({
      pid: 12345,
      status: "stopped",
      target: "process-group",
    });
    expect(kill).toHaveBeenCalledWith(-12345, "SIGTERM");
  });

  it("falls back from process-group SIGTERM to pid SIGTERM and reports a stale process", async () => {
    const kill = vi
      .spyOn(process, "kill")
      .mockImplementation((_pid: number, signal?: string | number) => {
        if (_pid === -12345 && signal === "SIGTERM") {
          throw errno("ESRCH");
        }
        if (signal === "SIGTERM") {
          throw errno("ESRCH");
        }
        return true;
      });

    await expect(BinaryLauncher.stopPid(12345)).resolves.toMatchObject({
      pid: 12345,
      status: "stale",
      target: "process",
    });

    expect(kill).toHaveBeenCalledWith(-12345, "SIGTERM");
    expect(kill).toHaveBeenCalledWith(12345, "SIGTERM");
  });

  it("reports a server seen gone as stopped, though its group answers once more", async () => {
    // A zombie collected while it is looked at: its group answers the signal, and `/proc` no
    // longer shows a member.
    const looks: number[] = [];
    vi.spyOn(process, "kill").mockImplementation((pid: number, signal?: string | number) => {
      if (signal === "SIGTERM") {
        return true;
      }
      if (pid === -12345) {
        looks.push(pid);
        if (looks.length === 2) {
          return true;
        }
      }
      throw errno("ESRCH");
    });

    await expect(BinaryLauncher.stopPid(12345)).resolves.toMatchObject({
      status: "stopped",
      signal: "SIGTERM",
    });
  });

  it("sends SIGKILL to the process group when SIGTERM does not stop it", async ({ clock }) => {
    const kill = vi
      .spyOn(process, "kill")
      .mockImplementation((_pid: number, _signal?: string | number) => {
        return true;
      });

    const stopped = BinaryLauncher.stopPid(12345);
    await clock.advanceAsync(12_500);

    await expect(stopped).resolves.toMatchObject({
      pid: 12345,
      status: "failed",
      target: "process-group",
      signal: "SIGKILL",
    });
    expect(kill).toHaveBeenCalledWith(-12345, "SIGTERM");
    expect(kill).toHaveBeenCalledWith(-12345, "SIGKILL");
  });
});

/**
 * The real `spawn`: this file mocks `node:child_process`, and the mock reaches the `daemon`
 * fixture's import of it too, so these tests start their processes with this and hand them over
 * with `daemon.adopt`.
 */
async function realSpawn(): Promise<typeof spawn> {
  const real = await vi.importActual<typeof import("node:child_process")>("node:child_process");
  return real.spawn;
}

/** The process group `/proc/<pid>/stat` puts a process in. */
function processGroupOf(pid: number): number {
  const stat = readFileSync(`/proc/${pid}/stat`, "utf8");
  return Number(stat.slice(stat.lastIndexOf(")") + 2).split(" ")[2]);
}

describe.skipIf(process.platform !== "linux")(
  "when a server has exited and nothing collects it",
  () => {
    /**
     * Starts a process that leads a process group of its own, as the server does, and exits at
     * once under a parent that never collects it, as an orphaned server does where PID 1 collects
     * nothing (a container started without an init).
     *
     * @returns Its pid, once it is a zombie that leads its group alone.
     */
    async function aZombieGroupLeader(daemon: Daemons): Promise<number> {
      const spawnReal = await realSpawn();
      // `setsid` gives `sleep 0` a group of its own, and `exec` leaves it a parent that never
      // collects it.
      const parent = spawnReal("sh", ["-c", "setsid sleep 0 & echo $!; exec sleep 30"], {
        detached: true,
        stdio: ["ignore", "pipe", "ignore"],
      });
      daemon.adopt(parent.pid ?? 0);
      const [line] = await once(parent.stdout, "data");
      const exited = Number(String(line).trim());
      await vi.waitFor(() => {
        // Where `setsid` forked, `$!` is a process that leads no group, and the group scan would go
        // untested.
        const stat = readFileSync(`/proc/${exited}/stat`, "utf8");
        if (!stat.includes(") Z ") || processGroupOf(exited) !== exited) {
          throw new Error(
            `${String(exited)} is not yet a zombie that leads its own group: ${stat}`,
          );
        }
      });
      return exited;
    }

    it("counts the server as gone", async ({ daemon }) => {
      const exited = await aZombieGroupLeader(daemon);

      const running = BinaryLauncher.isPidRunning(exited);

      expect(running).toBe(false);
    });

    it("counts its process group as gone", async ({ daemon }) => {
      const exited = await aZombieGroupLeader(daemon);

      const running = BinaryLauncher.isRunning(exited);

      expect(running).toBe(false);
    });
  },
);

describe.skipIf(process.platform !== "linux")(
  "when a server has exited and left a process in its group",
  () => {
    /**
     * Starts a process group whose leader has exited and been collected while another member runs
     * on, as a server's group is when the server exits before a helper it started.
     *
     * @returns The group's id, which is the pid of the leader that is gone.
     */
    async function aGroupWithoutItsLeader(daemon: Daemons): Promise<number> {
      const spawnReal = await realSpawn();
      // With job control, bash starts the pipeline in a group of its own, led by `sleep 0`. bash
      // is no member of that group and collects both, so `sleep 30` is left in it alone, under a
      // parent that collects it once the test ends it.
      const shell = spawnReal("bash", ["-c", "set -m; sleep 0 | sleep 30 & echo $!; wait"], {
        detached: true,
        stdio: ["ignore", "pipe", "ignore"],
      });
      const [line] = await once(shell.stdout, "data");
      const group = processGroupOf(Number(String(line).trim()));
      daemon.adopt(group);
      await vi.waitFor(() => {
        // Where bash runs without job control, the group is the shell's, and its leader stays.
        if (existsSync(`/proc/${String(group)}`)) {
          throw new Error(`the leader of group ${String(group)} has not yet been collected`);
        }
      });
      return group;
    }

    it("counts its process group as running", async ({ daemon }) => {
      const group = await aGroupWithoutItsLeader(daemon);

      const running = BinaryLauncher.isRunning(group);

      expect(running).toBe(true);
    });

    it("counts its process group as running where /proc shows none of its members", () => {
      // Above the largest pid Linux hands out, so /proc never holds it, as a /proc of another pid
      // namespace does not.
      const unseen = 2 ** 22 + 1;
      vi.spyOn(process, "kill").mockImplementation((pid: number) => {
        if (pid > 0) {
          throw errno("ESRCH");
        }
        return true;
      });

      const running = BinaryLauncher.isRunning(unseen);

      expect(running).toBe(true);
    });
  },
);

describe("reading a server's log file", () => {
  /** Where a server's log goes in `dir`, holding `content` if any is given. */
  async function aLogFile(dir: string, content?: string | Buffer): Promise<string> {
    const path = join(dir, "server.log");
    if (content !== undefined) {
      await writeFile(path, content);
    }
    return path;
  }

  it("reads the whole file first, then only what was appended", async ({ dir }) => {
    const path = await aLogFile(dir, "level=INFO msg=one\n");
    const log = new AppendedLog(path);

    await expect(log.next()).resolves.toBe("level=INFO msg=one\n");
    await appendFile(path, "level=WARN msg=two\n");
    await expect(log.next()).resolves.toBe("level=WARN msg=two\n");
    await expect(log.next()).resolves.toBe("");
  });

  it("keeps a character whole when a read ends inside it", async ({ dir }) => {
    const path = await aLogFile(dir, Buffer.from([0xc3]));
    const log = new AppendedLog(path);

    await expect(log.next()).resolves.toBe("");
    await appendFile(path, Buffer.from([0xa9, 0x0a]));
    await expect(log.next()).resolves.toBe("é\n");
  });

  it("reads a file that is not there yet as empty, and the file once it is", async ({ dir }) => {
    const path = await aLogFile(dir);
    const log = new AppendedLog(path);

    await expect(log.next()).resolves.toBe("");
    await writeFile(path, "level=INFO msg=up\n");
    await expect(log.next()).resolves.toBe("level=INFO msg=up\n");
  });

  it("reads a file that got shorter, as after it was deleted, from the top", async ({ dir }) => {
    const path = await aLogFile(dir, "level=INFO msg=a long first line\n");
    const log = new AppendedLog(path);
    await log.next();

    await writeFile(path, "level=INFO msg=b\n");

    await expect(log.next()).resolves.toBe("level=INFO msg=b\n");
  });

  it("reads a log made again after it was deleted from the top, even when it is longer", async ({
    dir,
  }) => {
    const path = await aLogFile(dir, "level=INFO msg=a\n");
    const log = new AppendedLog(path);
    await log.next();
    await rm(path);
    await log.next();

    await writeFile(path, "level=INFO msg=a much longer line\n");

    await expect(log.next()).resolves.toBe("level=INFO msg=a much longer line\n");
  });

  it.skipIf(process.platform === "win32")(
    "refuses to read a log that is a link to another file",
    async ({ dir, other }) => {
      await writeFile(join(other, "id_ed25519"), "secret");
      const path = await aLogFile(dir);
      await symlink(join(other, "id_ed25519"), path);

      const error = await rejectionOf(() => {
        return new AppendedLog(path).next();
      });

      expect(error).toBeInstanceOf(Error);
      expect(error).toMatchObject({ code: "ELINK" });
    },
  );

  it.skipIf(process.platform === "win32")(
    "refuses to read a log that is a named pipe",
    async ({ dir }) => {
      const path = await aLogFile(dir);
      execFileSync("mkfifo", [path]);

      const error = await rejectionOf(() => {
        return new AppendedLog(path).next();
      });

      expect(error).toBeInstanceOf(Error);
      expect(error).toMatchObject({ code: "ENOTFILE" });
    },
  );

  it("follows the file until it is stopped, handing over what was there apart from what came after", async ({
    dir,
  }) => {
    const path = await aLogFile(dir, "level=INFO msg=one\n");
    const stop = new AbortController();
    const existing: string[] = [];
    const appended: string[] = [];
    const waits: number[] = [];
    const clock = new ManualClock(() => {
      waits.push(1);
      if (waits.length === 1) {
        appendFileSync(path, "level=WARN msg=two\n");
      } else {
        stop.abort();
      }
    });

    await BinaryLauncher.followLogs(
      path,
      { existing: (text) => existing.push(text), appended: (text) => appended.push(text) },
      { clock, signal: stop.signal },
    );

    expect(existing).toEqual(["level=INFO msg=one\n"]);
    expect(appended).toEqual(["level=WARN msg=two\n"]);
  });
});

function errno(code: string): NodeJS.ErrnoException {
  const error = new Error(code) as NodeJS.ErrnoException;
  error.code = code;
  return error;
}
