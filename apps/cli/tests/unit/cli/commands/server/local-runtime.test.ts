import { chmod, mkdir, readFile, stat, writeFile } from "node:fs/promises";
import type { RequestListener } from "node:http";
import { join } from "node:path";

import { describe, expect, vi } from "vitest";

import { LocalRuntime, type RuntimeMetadata } from "@/lib/server";
import Reset from "@/cli/commands/server/reset";
import {
  aMachineRunning,
  expectedPublicCliCommand,
  parseJson,
  runCliForTest,
} from "@tests/helpers/run-cli";
import type { Daemons } from "@tests/fixtures/daemon";
import { cliPackageRoot } from "@tests/helpers/oclif-build";
import { it } from "@tests/fixtures";
import { type Answer, answering } from "@tests/helpers/keyboard";
import { asTerminal } from "@tests/fixtures/terminal";
import { asOneLine } from "@tests/helpers/one-line";
import { Folder } from "@/lib/folder";

/**
 * The three ways a local server is told not to bootstrap the platform project:
 * the shell, the project's own env file, and a pin to another project. Each
 * must leave the start without a local admin.
 */
const PLATFORM_OPT_OUTS: { how: string; env: Record<string, string>; envLocal?: string }[] = [
  { how: "the shell opts out", env: { NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT: "false" } },
  { how: ".env.local opts out", env: {}, envLocal: "NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT=false\n" },
  {
    how: "the server is pinned to its own project",
    env: { NEXTGEN_PLATFORM_PROJECT_ID: "proj_custom" },
  },
];

describe("local runtime commands", () => {
  it("doctor --json passes with the binary runtime before app setup", async ({
    port,
    dir: cwd,
    other,
  }) => {
    const fake = await fakeServerBinary(other);

    const result = await runCliForTest(["doctor", "--cwd", cwd, "--json", "--port", String(port)], {
      ZITADEL_SERVER_BINARY: fake.binPath,
    });

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      status: string;
      data: { ok: boolean; runtime: string; checks: Array<{ name: string; status: string }> };
    };
    expect(envelope.status).toBe("ok");
    expect(envelope.data.ok).toBe(true);
    expect(envelope.data.runtime).toBe("binary");
    expect(envelope.data.checks.find((check) => check.name === "server-binary")).toMatchObject({
      status: "pass",
    });
    await expect(stat(join(cwd, ".zitadel"))).rejects.toMatchObject({ code: "ENOENT" });
  });

  it("doctor --json passes with Docker mocked before app setup", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeDocker(other, daemon);

    const result = await runCliForTest(
      ["doctor", "--cwd", cwd, "--json", "--runtime", "docker", "--port", String(port)],
      {
        PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
        DOCKER_LOG: fake.logPath,
      },
    );
    const defaultImage = await expectedDefaultImage();

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as { status: string; data: { ok: boolean } };
    expect(envelope.status).toBe("ok");
    expect(envelope.data.ok).toBe(true);
    await expect(stat(join(cwd, ".zitadel"))).rejects.toMatchObject({ code: "ENOENT" });

    const dockerCalls = await readDockerCalls(fake.logPath);
    expect(dockerCalls).toContainEqual(["image", "inspect", defaultImage]);
    expect(dockerCalls).toContainEqual(["manifest", "inspect", defaultImage]);
    expect(dockerCalls.some((args) => args[0] === "pull")).toBe(false);
  });

  it("doctor warns when Docker is unreachable before app setup", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeDocker(other, daemon, { dockerAvailable: false });

    const result = await runCliForTest(
      ["doctor", "--cwd", cwd, "--json", "--runtime", "docker", "--port", String(port)],
      {
        PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
        DOCKER_LOG: fake.logPath,
      },
    );

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      status: string;
      warnings: string[];
      data: {
        ok: boolean;
        checks: Array<{ name: string; status: string; message: string }>;
        next_actions: string[];
        next_commands: string[];
      };
    };
    expect(envelope.status).toBe("ok");
    expect(envelope.data.ok).toBe(true);
    expect(envelope.warnings.join("\n")).toContain("Docker is not reachable");
    expect(envelope.data.next_actions.join("\n")).toContain("managed local runtime");
    expect(envelope.data.next_actions.join("\n")).toContain("--server <url>");
    expect(envelope.data.next_commands).toContain("docker version");
    expect(envelope.data.next_commands).toContain(
      expectedPublicCliCommand(`doctor --runtime docker --port ${port} --cwd ${cwd}`),
    );
    expect(envelope.data.checks.find((check) => check.name === "docker-cli")).toMatchObject({
      status: "warn",
    });
  });

  it("does not print duplicate warning lines in human doctor output", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeDocker(other, daemon, { dockerAvailable: false });

    const result = await runCliForTest(
      ["doctor", "--cwd", cwd, "--runtime", "docker", "--port", String(port)],
      {
        PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
        DOCKER_LOG: fake.logPath,
      },
    );

    expect(result.exitCode).toBe(0);
    expect(result.stdout).toContain("[!] Local server");
    expect(result.stdout).toContain("Docker is not reachable");
    expect(result.stdout).not.toContain("Warning: docker-cli:");
    expect(result.stdout).not.toContain("Warning: image:");
  });

  it("doctor warns about unavailable images without pulling", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeDocker(other, daemon, { imageAvailable: false });

    const result = await runCliForTest(
      [
        "doctor",
        "--cwd",
        cwd,
        "--json",
        "--runtime",
        "docker",
        "--port",
        String(port),
        "--image",
        "missing:test",
      ],
      {
        PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
        DOCKER_LOG: fake.logPath,
      },
    );

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      status: string;
      warnings: string[];
      data: { ok: boolean; checks: Array<{ name: string; status: string; message: string }> };
    };
    expect(envelope.status).toBe("ok");
    expect(envelope.data.ok).toBe(true);
    expect(envelope.warnings.join("\n")).toContain("Image missing:test is not available");
    expect(envelope.data.checks.find((check) => check.name === "image")).toMatchObject({
      status: "warn",
    });

    const dockerCalls = await readDockerCalls(fake.logPath);
    expect(dockerCalls).toContainEqual(["image", "inspect", "missing:test"]);
    expect(dockerCalls).toContainEqual(["manifest", "inspect", "missing:test"]);
    expect(dockerCalls.some((args) => args[0] === "pull")).toBe(false);
  });

  it("doctor still fails when existing local runtime metadata is unhealthy", async ({
    port,
    dir: cwd,
    other,
    daemon,
    serve,
  }) => {
    const fake = await fakeDocker(other, daemon);
    const serverUrl = await serve(health(false));
    await LocalRuntime.write(Folder.of(cwd), runtimeFor(cwd, serverUrl));

    const result = await runCliForTest(["doctor", "--cwd", cwd, "--json", "--port", String(port)], {
      PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
      DOCKER_LOG: fake.logPath,
    });

    expect(result.exitCode).toBe(3);
    const envelope = parseJson(result.stdout) as {
      status: string;
      hint: string;
      next_commands: string[];
      details: { checks: Array<{ name: string; status: string }> };
    };
    expect(envelope.status).toBe("error");
    expect(envelope.hint).toContain("Existing local runtime metadata");
    expect(envelope.next_commands).toContain(expectedPublicCliCommand(`start --cwd ${cwd}`));
    expect(envelope.next_commands).toContain(
      expectedPublicCliCommand(`reset --force --cwd ${cwd}`),
    );
    expect(envelope.details.checks.find((check) => check.name === "runtime")).toMatchObject({
      status: "fail",
    });
  });

  it("doctor fails with E_PORT_IN_USE when the requested local port is occupied", async ({
    dir: cwd,
    other,
    serve,
  }) => {
    const fake = await fakeServerBinary(other);
    const serverUrl = await serve(health());
    const port = Number(new URL(serverUrl).port);

    const result = await runCliForTest(["doctor", "--cwd", cwd, "--json", "--port", String(port)], {
      ZITADEL_SERVER_BINARY: fake.binPath,
    });

    expect(result.exitCode).toBe(5);
    const envelope = parseJson(result.stdout) as {
      code: string;
      details: { checks: Array<{ name: string; status: string; message: string }> };
      status: string;
    };
    expect(envelope.status).toBe("error");
    expect(envelope.code).toBe("E_PORT_IN_USE");
    expect(envelope.details.checks.find((check) => check.name === "port")).toMatchObject({
      status: "fail",
    });
  });

  it("doctor warns about other host-wide managed runtime processes and suggests stop --all", async ({
    port,
    dir: cwd,
    other,
  }) => {
    const fake = await fakeServerBinary(other);
    const servers = aMachineRunning({
      pid: 999_991,
      ppid: 1,
      command: "/usr/local/bin/node /tmp/app/node_modules/@zitadel/server/bin/zitadel-server.js",
    });

    const result = await runCliForTest(
      ["doctor", "--cwd", cwd, "--json", "--port", String(port)],
      { ZITADEL_SERVER_BINARY: fake.binPath },
      undefined,
      servers,
    );

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      data: {
        checks: Array<{
          details?: { scope?: string };
          message: string;
          name: string;
          status: string;
        }>;
        next_commands?: string[];
      };
      warnings: string[];
    };
    expect(envelope.warnings.join("\n")).toContain("managed-runtime-processes");
    expect(envelope.data.next_commands).toContain(
      expectedPublicCliCommand(`stop --all --cwd ${cwd}`),
    );
    expect(
      envelope.data.checks.find((check) => check.name === "managed-runtime-processes"),
    ).toMatchObject({
      status: "warn",
      message: expect.stringContaining("other local Zitadel server is running"),
      details: { scope: "host" },
    });
  });

  it("start fails before image work when Docker is unreachable", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeDocker(other, daemon, { dockerAvailable: false });

    const result = await runCliForTest(
      ["start", "--cwd", cwd, "--json", "--runtime", "docker", "--port", String(port)],
      {
        PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
        DOCKER_LOG: fake.logPath,
      },
    );

    expect(result.exitCode).toBe(3);
    const envelope = parseJson(result.stdout) as {
      status: string;
      code: string;
      hint: string;
      next_commands: string[];
      details: { message: string };
    };
    expect(envelope.status).toBe("error");
    expect(envelope.code).toBe("E_VALIDATION");
    expect(envelope.hint).toContain("managed local runtime");
    expect(envelope.hint).toContain("--server <url>");
    expect(envelope.next_commands).toContain("docker version");
    expect(envelope.next_commands).toContain(
      expectedPublicCliCommand(`start --runtime docker --port ${port} --cwd ${cwd}`),
    );
    expect(envelope.details.message).toContain("remote or cloud setup can continue");

    const dockerCalls = await readDockerCalls(fake.logPath);
    expect(dockerCalls).toEqual([["version", "--format", "{{.Server.Version}}"]]);
  });

  it("start hands NEXTGEN_* variables from .env.local and .env to the runtime, names only on disk", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeServerBinary(other);
    const serverUrl = `http://127.0.0.1:${String(port)}`;
    await writeFile(
      join(cwd, ".env.local"),
      "NEXTGEN_GOOGLE_SECRET=canary-local\nUNDECLARED_SECRET=canary-undeclared\n",
      "utf8",
    );
    await writeFile(
      join(cwd, ".env"),
      "NEXTGEN_GOOGLE_SECRET=canary-base\nNEXTGEN_GITHUB_SECRET=canary-github\n",
      "utf8",
    );

    const result = await runCliForTest(["start", "--cwd", cwd, "--json", "--port", String(port)], {
      ZITADEL_SERVER_BINARY: fake.binPath,
    });

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      status: string;
      data: { runtime: { pid: number; env: { injected: string[] } } };
    };
    expect(envelope.status).toBe("ok");
    daemon.adopt(envelope.data.runtime.pid);

    // The child received the NEXTGEN_* variables, .env.local first, and
    // nothing else from the files.
    await expect(childEnv(serverUrl, "NEXTGEN_GOOGLE_SECRET")).resolves.toBe("canary-local");
    await expect(childEnv(serverUrl, "NEXTGEN_GITHUB_SECRET")).resolves.toBe("canary-github");
    await expect(childEnv(serverUrl, "UNDECLARED_SECRET")).resolves.toBeUndefined();
    // The local defaults ride along: loopback is fetchable on a local server.
    await expect(childEnv(serverUrl, "NEXTGEN_HTTPCLIENT_ALLOW_LIST")).resolves.toBe(
      "localhost,127.0.0.0/8,::1/128",
    );

    // Names only, in the envelope and on disk.
    expect(envelope.data.runtime.env).toEqual({
      injected: ["NEXTGEN_GITHUB_SECRET", "NEXTGEN_GOOGLE_SECRET", "NEXTGEN_HTTPCLIENT_ALLOW_LIST"],
    });
    expect(result.stdout).not.toContain("canary");
    expect(result.stderr).not.toContain("canary");
    const runtimeFile = await readFile(join(cwd, LocalRuntime.FILE), "utf8");
    expect(runtimeFile).not.toContain("canary");
    expect((await LocalRuntime.read(Folder.of(cwd)))?.env).toEqual(envelope.data.runtime.env);

    const status = await runCliForTest(["status", "--cwd", cwd, "--json"]);
    expect(status.exitCode).toBe(0);
    expect(status.stdout).not.toContain("canary");
    expect(parseJson(status.stdout)).toMatchObject({
      data: { server: { runtime: { env: envelope.data.runtime.env } } },
    });

    // A second start reuses the healthy runtime and keeps the recorded names.
    const again = await runCliForTest(["start", "--cwd", cwd, "--json", "--port", String(port)], {
      ZITADEL_SERVER_BINARY: fake.binPath,
    });
    expect(again.exitCode).toBe(0);
    expect(parseJson(again.stdout)).toMatchObject({
      data: {
        title: "Local Zitadel server is already running",
        runtime: { env: envelope.data.runtime.env },
      },
    });

    const stop = await runCliForTest(["stop", "--cwd", cwd, "--json"]);
    expect(stop.exitCode).toBe(0);
  });

  it("start reuses a healthy container and keeps the variable names recorded for it", async ({
    dir: cwd,
    other,
    daemon,
    serve,
  }) => {
    const image = await expectedDefaultImage();
    const fake = await fakeDocker(other, daemon, { existingContainerImage: image });
    const serverUrl = await serve(health());
    const port = Number(new URL(serverUrl).port);
    const recorded = { injected: ["NEXTGEN_GOOGLE_SECRET"] };
    await LocalRuntime.write(Folder.of(cwd), {
      ...runtimeFor(cwd, serverUrl),
      image,
      env: recorded,
    } as Parameters<typeof LocalRuntime.write>[1]);

    const result = await runCliForTest(
      ["start", "--cwd", cwd, "--json", "--runtime", "docker", "--port", String(port)],
      {
        PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
        DOCKER_LOG: fake.logPath,
      },
    );

    expect(result.exitCode).toBe(0);
    expect(parseJson(result.stdout)).toMatchObject({
      data: { title: "Local Zitadel server is already running", runtime: { env: recorded } },
    });
    expect((await LocalRuntime.read(Folder.of(cwd)))?.env).toEqual(recorded);
    const dockerCalls = await readDockerCalls(fake.logPath);
    expect(dockerCalls.some((args) => args[0] === "run")).toBe(false);
  });

  it("start restarts a server another CLI release started instead of reusing it", async ({
    port,
    dir: cwd,
    other,
    daemon,
    terminal,
  }) => {
    // After an upgrade the folder may still run the previous release's server.
    // Its API is that release's, and setup against it fails halfway.
    const fake = await fakeServerBinary(other);

    const older = await runCliForTest(["start", "--cwd", cwd, "--json", "--port", String(port)], {
      ZITADEL_SERVER_BINARY: fake.binPath,
      ZITADEL_SERVER_BINARY_VERSION: "1.0.0-alpha.1",
    });
    expect(older.exitCode).toBe(0);
    const olderPid = (parseJson(older.stdout) as { data: { runtime: { pid: number } } }).data
      .runtime.pid;
    daemon.adopt(olderPid);

    terminal.tty(true);
    const newer = await runCliForTest(["start", "--cwd", cwd, "--port", String(port)], {
      ZITADEL_SERVER_BINARY: fake.binPath,
      ZITADEL_SERVER_BINARY_VERSION: "1.0.0-alpha.2",
    });

    expect(newer.exitCode).toBe(0);
    expect(newer.stdout).toContain(
      "Restarting the local Zitadel server on 1.0.0-alpha.2: it ran 1.0.0-alpha.1.",
    );
    expect(newer.stdout).not.toContain("already running");
    const runtime = await LocalRuntime.read(Folder.of(cwd));
    expect(runtime).toMatchObject({ backend: "binary", server_version: "1.0.0-alpha.2" });
    const newerPid = runtime?.backend === "binary" ? runtime.pid : 0;
    daemon.adopt(newerPid);
    expect(newerPid).not.toBe(olderPid);
    expect(() => process.kill(olderPid, 0)).toThrow();

    const stop = await runCliForTest(["stop", "--cwd", cwd, "--json"]);
    expect(stop.exitCode).toBe(0);
  });

  it("start --json defaults to the npm binary runtime and writes metadata", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeServerBinary(other);
    const serverUrl = `http://127.0.0.1:${String(port)}`;

    const result = await runCliForTest(["start", "--cwd", cwd, "--json", "--port", String(port)], {
      ZITADEL_SERVER_BINARY: fake.binPath,
    });

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      status: string;
      data: {
        runtime: { backend: string; pid: number; log_path: string; server_package: string };
        urls: { api: string };
        console?: unknown;
        next_actions: string[];
        next_commands: string[];
      };
    };
    expect(envelope.status).toBe("ok");
    expect(envelope.data.urls.api).toBe(serverUrl);
    expect(envelope.data.runtime).toMatchObject({
      backend: "binary",
      log_path: LocalRuntime.paths(cwd).logFile,
      server_package: "@zitadel/server",
    });
    expect(envelope.data.runtime.pid).toBeGreaterThan(0);
    daemon.adopt(envelope.data.runtime.pid);
    // The console is not part of what `start` reports: it has nothing to show
    // before `project create` attaches a project, so `console` is where its link comes from.
    expect(envelope.data.console).toBeUndefined();
    expect(envelope.data.urls).toMatchObject({ console: `${serverUrl}/ui/console/` });
    expect(envelope.data.next_commands).toEqual([
      expectedPublicCliCommand(`project create --origin '<url>' --server local --cwd ${cwd}`),
    ]);
    expect(envelope.data.next_actions).toContainEqual(expect.stringContaining(" logs --follow"));

    const runtime = await LocalRuntime.read(Folder.of(cwd));
    expect(runtime).toMatchObject({
      backend: "binary",
      port,
      server_url: serverUrl,
      data_dir: LocalRuntime.paths(cwd).dataDir,
    });
    await expect(readFile(join(cwd, ".gitignore"), "utf8")).resolves.toContain(".zitadel/local/");

    const logs = await runCliForTest(["logs", "--cwd", cwd, "--json", "--tail", "20"]);
    expect(logs.exitCode).toBe(0);
    expect(parseJson(logs.stdout)).toMatchObject({
      status: "ok",
      data: {
        runtime: { backend: "binary" },
        logs: expect.stringContaining("fake zitadel server listening"),
      },
    });

    const stop = await runCliForTest(["stop", "--cwd", cwd, "--json"]);
    expect(stop.exitCode).toBe(0);
  });

  it("start tells a person to create an app next, without a console link", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeServerBinary(other);

    const result = await runCliForTest(["start", "--cwd", cwd, "--port", String(port)], {
      ZITADEL_SERVER_BINARY: fake.binPath,
    });

    expect(result.exitCode).toBe(0);
    expect(result.stdout).toContain("Local Zitadel server is ready");
    expect(result.stdout).toContain("  Add sign-in to an app: in its directory");
    expect(result.stdout).toContain(
      `  $ ${expectedPublicCliCommand(`project create --origin '<url>' --server local --cwd ${cwd}`)}`,
    );
    expect(result.stdout).not.toContain("handoff");
    expect(result.stdout).not.toContain(expectedPublicCliCommand("console"));
    expect(result.stderr).not.toContain("console sign-in link");
    const runtime = await LocalRuntime.read(Folder.of(cwd));
    if (runtime?.backend === "binary") {
      daemon.adopt(runtime.pid);
    }
    await runCliForTest(["stop", "--cwd", cwd, "--json"]);
  });

  it("start fails with E_PORT_IN_USE when a foreign listener owns the requested port", async ({
    dir: cwd,
    other,
    serve,
  }) => {
    const fake = await fakeServerBinary(other);
    const serverUrl = await serve(health());
    const port = Number(new URL(serverUrl).port);

    const result = await runCliForTest(["start", "--cwd", cwd, "--json", "--port", String(port)], {
      ZITADEL_SERVER_BINARY: fake.binPath,
    });

    expect(result.exitCode).toBe(5);
    const envelope = parseJson(result.stdout) as {
      code: string;
      details: { listeners: unknown[]; port: number };
      next_commands?: string[];
      status: string;
    };
    expect(envelope.status).toBe("error");
    expect(envelope.code).toBe("E_PORT_IN_USE");
    expect(envelope.details.port).toBe(port);
    expect(envelope.details.listeners.length).toBeGreaterThan(0);
    expect(envelope.next_commands).toContain(expectedPublicCliCommand(`stop --all --cwd ${cwd}`));
  });

  // The platform project and the local admin travel together: a harness that
  // wants a bare single-project instance opts out of both (the e2e project's
  // console real and embedded lanes do). The project's env files reach the server over
  // the shell and the user file forces the bootstrap on, so an opt-out in
  // `.env.local` must be read by the CLI too. And the server refuses to
  // bootstrap the platform project while pinned to another one, so a pin means
  // no local admin rather than a start that fails.
  it.for(PLATFORM_OPT_OUTS)(
    "start creates no local admin when $how",
    async ({ env, envLocal }, { port, dir: cwd, other, daemon }) => {
      if (envLocal) await writeFile(join(cwd, ".env.local"), envLocal);
      const fake = await fakeServerBinary(other);

      const result = await runCliForTest(
        ["start", "--cwd", cwd, "--json", "--port", String(port)],
        {
          ZITADEL_SERVER_BINARY: fake.binPath,
          ...env,
        },
      );

      expect(result.exitCode).toBe(0);
      const envelope = parseJson(result.stdout) as {
        status: string;
        data: { runtime: { pid: number }; console?: unknown; next_commands: string[] };
      };
      expect(envelope.status).toBe("ok");
      daemon.adopt(envelope.data.runtime.pid);
      // No admin, and no console in the report either way.
      expect(envelope.data.console).toBeUndefined();
      expect(envelope.data.next_commands).toEqual([
        expectedPublicCliCommand(`project create --origin '<url>' --server local --cwd ${cwd}`),
      ]);
      await expect(readFile(join(cwd, ".zitadel/local/admin.json"), "utf8")).rejects.toThrow();
      await expect(readFile(join(cwd, ".zitadel/local/admin-user.json"), "utf8")).rejects.toThrow();
      // And the server is started without the bootstrap user document.
      const commandLine = (await LocalRuntime.read(Folder.of(cwd))) as
        | { command?: string }
        | undefined;
      expect(commandLine?.command ?? "").not.toContain("--user-file");
    },
  );

  it("start fails if its spawned binary exits even when another health server appears", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeExitingServerWithForeignHealth(other, daemon);

    const result = await runCliForTest(["start", "--cwd", cwd, "--json", "--port", String(port)], {
      ZITADEL_SERVER_BINARY: fake.binPath,
    });

    expect(result.exitCode).toBe(4);
    const envelope = parseJson(result.stdout) as { code: string; message: string; status: string };
    expect(envelope.status).toBe("error");
    expect(envelope.code).toBe("E_NETWORK");
    expect(envelope.message).toContain("process exited before becoming healthy");
  });

  it("start --json starts the single-container runtime and writes metadata", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeDocker(other, daemon);
    const serverUrl = `http://127.0.0.1:${String(port)}`;

    const result = await runCliForTest(
      ["start", "--cwd", cwd, "--json", "--runtime", "docker", "--port", String(port)],
      {
        PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
        DOCKER_LOG: fake.logPath,
      },
    );

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      status: string;
      data: { urls: { api: string }; next_actions: string[]; next_commands: string[] };
    };
    expect(envelope.status).toBe("ok");
    expect(envelope.data.urls.api).toBe(serverUrl);
    expect(envelope.data.next_actions.join("\n")).toContain(
      "create a project with the URL the app is served from",
    );
    expect(envelope.data.next_actions.join("\n")).toContain("zitadel-add-login skill");
    // As in the binary case: project create is the only next step, and no `console` one.
    expect(envelope.data.next_commands).toEqual([
      expectedPublicCliCommand(`project create --origin '<url>' --server local --cwd ${cwd}`),
    ]);
    expect(envelope.data.next_commands).not.toContain("npm install");
    expect(envelope.data.next_commands).not.toContain("npm run dev");

    const runtime = await LocalRuntime.read(Folder.of(cwd));
    expect(runtime?.server_url).toBe(serverUrl);
    await expect(readFile(join(cwd, ".gitignore"), "utf8")).resolves.toContain(".zitadel/local/");

    const dockerCalls = await readDockerCalls(fake.logPath);
    const runCall = dockerCalls.find((args) => args[0] === "run");
    expect(runCall).toBeDefined();
    expect(runCall?.join(" ")).toContain(
      `${LocalRuntime.paths(cwd).dataDir}:${LocalRuntime.CONTAINER_DATA_DIR}`,
    );
    expect(runCall?.join(" ")).toContain(
      `NEXTGEN_SERVER_DATA_DIR=${LocalRuntime.CONTAINER_DATA_DIR}`,
    );
    expect(runCall?.join(" ")).not.toContain("NEXTGEN_SERVER_ENCRYPTION_KEY");
    expect(runImage(runCall)).toBe(await expectedDefaultImage());
  });

  it("start uses a prebuilt local image without pulling it", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeDocker(other, daemon, { imageExists: true });

    const result = await runCliForTest(
      ["start", "--cwd", cwd, "--json", "--port", String(port), "--image", "zitadel-nextgen:test"],
      {
        PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
        DOCKER_LOG: fake.logPath,
      },
    );

    expect(result.exitCode).toBe(0);
    const dockerCalls = await readDockerCalls(fake.logPath);
    expect(dockerCalls).toContainEqual(["image", "inspect", "zitadel-nextgen:test"]);
    expect(dockerCalls.some((args) => args[0] === "pull")).toBe(false);
    expect(runImage(dockerCalls.find((args) => args[0] === "run"))).toBe("zitadel-nextgen:test");
  });

  it("start uses ZITADEL_LOCAL_IMAGE before the derived alpha image", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeDocker(other, daemon, { imageExists: true });

    const result = await runCliForTest(
      ["start", "--cwd", cwd, "--json", "--runtime", "docker", "--port", String(port)],
      {
        PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
        DOCKER_LOG: fake.logPath,
        ZITADEL_LOCAL_IMAGE: "zitadel-nextgen:env",
      },
    );

    expect(result.exitCode).toBe(0);
    const dockerCalls = await readDockerCalls(fake.logPath);
    expect(runImage(dockerCalls.find((args) => args[0] === "run"))).toBe("zitadel-nextgen:env");
  });

  it("start --image overrides ZITADEL_LOCAL_IMAGE", async ({ port, dir: cwd, other, daemon }) => {
    const fake = await fakeDocker(other, daemon, { imageExists: true });

    const result = await runCliForTest(
      [
        "start",
        "--cwd",
        cwd,
        "--json",
        "--port",
        String(port),
        "--image",
        "zitadel-nextgen:override",
      ],
      {
        PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
        DOCKER_LOG: fake.logPath,
        ZITADEL_LOCAL_IMAGE: "zitadel-nextgen:env",
      },
    );

    expect(result.exitCode).toBe(0);
    const dockerCalls = await readDockerCalls(fake.logPath);
    expect(runImage(dockerCalls.find((args) => args[0] === "run"))).toBe(
      "zitadel-nextgen:override",
    );
  });

  it("start replaces an existing container from another image", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeDocker(other, daemon, {
      existingContainerImage: "ghcr.io/zitadel/nextgen:old",
    });

    const result = await runCliForTest(
      ["start", "--cwd", cwd, "--json", "--runtime", "docker", "--port", String(port)],
      {
        PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
        DOCKER_LOG: fake.logPath,
      },
    );

    expect(result.exitCode).toBe(0);
    const dockerCalls = await readDockerCalls(fake.logPath);
    expect(dockerCalls.some((args) => args[0] === "stop")).toBe(true);
    expect(dockerCalls.some((args) => args[0] === "rm")).toBe(true);
    expect(runImage(dockerCalls.find((args) => args[0] === "run"))).toBe(
      await expectedDefaultImage(),
    );
  });

  it("start removes Docker runtime metadata before switching to the binary runtime", async ({
    port,
    dir: cwd,
    other,
    daemon,
  }) => {
    const fakeDockerRuntime = await fakeDocker(other, daemon, {
      existingContainerImage: "ghcr.io/zitadel/nextgen:old",
    });
    const fakeBinary = await fakeServerBinary(other);
    const serverUrl = `http://127.0.0.1:${String(port)}`;
    const containerName = LocalRuntime.containerName(cwd);
    await LocalRuntime.write(Folder.of(cwd), runtimeFor(cwd, serverUrl));

    const result = await runCliForTest(
      ["start", "--cwd", cwd, "--json", "--runtime", "binary", "--port", String(port)],
      {
        PATH: `${fakeDockerRuntime.binDir}:${process.env.PATH ?? ""}`,
        DOCKER_LOG: fakeDockerRuntime.logPath,
        ZITADEL_SERVER_BINARY: fakeBinary.binPath,
      },
    );

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      status: string;
      data: { runtime: { backend: string; pid: number } };
    };
    expect(envelope.status).toBe("ok");
    expect(envelope.data.runtime.backend).toBe("binary");
    daemon.adopt(envelope.data.runtime.pid);

    const dockerCalls = await readDockerCalls(fakeDockerRuntime.logPath);
    expect(dockerCalls.some((args) => args[0] === "inspect" && args.at(-1) === containerName)).toBe(
      true,
    );
    expect(dockerCalls).toContainEqual(["stop", containerName]);
    expect(dockerCalls).toContainEqual(["rm", containerName]);
  });

  it("logs without runtime suggests the published start command", async ({
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeDocker(other, daemon);

    const result = await runCliForTest(["logs", "--cwd", cwd, "--json"], {
      PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
      DOCKER_LOG: fake.logPath,
    });

    expect(result.exitCode).toBe(3);
    const envelope = parseJson(result.stdout) as {
      status: string;
      next_commands?: string[];
    };
    expect(envelope.status).toBe("error");
    expect(envelope.next_commands).toEqual([expectedPublicCliCommand(`start --cwd ${cwd}`)]);
  });

  it("stop succeeds without suggesting a restart", async ({ dir: cwd, other, daemon }) => {
    const fake = await fakeDocker(other, daemon);

    const result = await runCliForTest(["stop", "--cwd", cwd, "--json"], {
      PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
      DOCKER_LOG: fake.logPath,
    });

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      status: string;
      data: { next_commands?: string[] };
    };
    expect(envelope.status).toBe("ok");
    expect(envelope.data.next_commands).toBeUndefined();
  });

  it("stop --dry-run suggests the published stop command", async ({ dir: cwd, other, daemon }) => {
    const fake = await fakeDocker(other, daemon);

    const result = await runCliForTest(["stop", "--cwd", cwd, "--json", "--dry-run"], {
      PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
      DOCKER_LOG: fake.logPath,
    });

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      status: string;
      data: { next_commands?: string[] };
    };
    expect(envelope.status).toBe("ok");
    expect(envelope.data.next_commands).toEqual([expectedPublicCliCommand(`stop --cwd ${cwd}`)]);
  });

  it("stop --all reports only discovered CLI-managed runtime candidates", async ({ dir: cwd }) => {
    const servers = aMachineRunning({
      pid: 999_981,
      ppid: 1,
      command: "/usr/local/bin/node /tmp/app/node_modules/@zitadel/server/bin/zitadel-server.js",
    });

    const result = await runCliForTest(
      ["stop", "--cwd", cwd, "--json", "--all"],
      {},
      undefined,
      servers,
    );

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      data: {
        sweep: {
          count: number;
          results: Array<{ process: { pid: number }; stop_result: { status: string } }>;
          scope: string;
        };
      };
      status: string;
    };
    expect(envelope.status).toBe("ok");
    expect(envelope.data.sweep.scope).toBe("host");
    expect(envelope.data.sweep.count).toBe(1);
    expect(envelope.data.sweep.results).toEqual([
      {
        process: expect.objectContaining({ pid: 999_981 }),
        stop_result: expect.objectContaining({ status: "stale" }),
      },
    ]);
  });

  it("stop --all --dry-run stops nothing and lists what it would stop", async ({ dir: cwd }) => {
    const servers = aMachineRunning({
      pid: process.pid,
      ppid: 1,
      command: "/usr/local/bin/node /tmp/app/node_modules/@zitadel/server/bin/zitadel-server.js",
    });

    const result = await runCliForTest(
      ["stop", "--cwd", cwd, "--json", "--all", "--dry-run"],
      {},
      undefined,
      servers,
    );

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      data: { dry_run: boolean; title: string; sweep: { count: number; results?: unknown } };
      status: string;
    };
    expect(envelope.status).toBe("ok");
    expect(envelope.data.dry_run).toBe(true);
    expect(envelope.data.title).toMatch(/ \(dry run\)$/);
    expect(envelope.data.sweep.count).toBe(1);
    expect(envelope.data.sweep.results).toBeUndefined();
    expect(() => process.kill(process.pid, 0)).not.toThrow();
  });

  it("reset --force deletes local runtime data without suggesting a restart", async ({
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeDocker(other, daemon);
    const paths = LocalRuntime.paths(cwd);
    await mkdir(paths.dataDir, { recursive: true });
    await writeFile(join(paths.dataDir, "sample"), "data");
    await LocalRuntime.write(Folder.of(cwd), runtimeFor(cwd, "http://localhost:8080"));

    const result = await runCliForTest(["reset", "--cwd", cwd, "--json", "--force"], {
      PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
      DOCKER_LOG: fake.logPath,
    });

    expect(result.exitCode).toBe(0);
    const envelope = parseJson(result.stdout) as {
      status: string;
      data: { next_commands?: string[] };
    };
    expect(envelope.status).toBe("ok");
    expect(envelope.data.next_commands).toBeUndefined();
    await expect(stat(paths.dataDir)).rejects.toMatchObject({ code: "ENOENT" });
    await expect(LocalRuntime.read(Folder.of(cwd))).resolves.toBeUndefined();
  });

  describe("reset asked on a terminal", () => {
    // The built CLI bundles its own prompts, so it can only be answered by
    // running the command from source.
    const resetting = async (cwd: string, answers: Answer[]) => {
      const paths = LocalRuntime.paths(cwd);
      await mkdir(paths.dataDir, { recursive: true });
      await writeFile(join(cwd, LocalRuntime.ADMIN_FILE), "{}");
      await LocalRuntime.write(Folder.of(cwd), runtimeFor(cwd, "http://localhost:8080"));
      const talk = answering(...answers);
      const outcome = await asTerminal(() =>
        Reset.run(["--cwd", cwd], cliPackageRoot).then(
          (envelope) => ({ envelope: JSON.parse(JSON.stringify(envelope)) as unknown }),
          (error: unknown) => ({ error }),
        ),
      );
      return {
        cwd,
        outcome,
        asked: talk.asked(),
        kept: await stat(paths.dataDir).then(
          () => true,
          () => false,
        ),
      };
    };

    it("is skipped, deleting nothing, when the answer is no", async ({ dir }) => {
      const { outcome, kept } = await resetting(dir, [false]);

      expect(outcome).toMatchObject({
        envelope: { status: "skipped", reason: "reset-cancelled" },
      });
      expect(kept).toBe(true);
    });

    it("deletes the data but keeps the local admin when the answer is yes", async ({
      dir,
      other,
      daemon,
    }) => {
      const fake = await fakeDocker(other, daemon);
      vi.stubEnv("PATH", `${fake.binDir}:${process.env.PATH ?? ""}`);
      vi.stubEnv("DOCKER_LOG", fake.logPath);
      const { outcome, kept, cwd } = await resetting(dir, [true]);

      expect(outcome).toMatchObject({ envelope: { status: "ok" } });
      expect(kept).toBe(false);
      await expect(stat(join(cwd, LocalRuntime.ADMIN_FILE))).resolves.toBeDefined();
      await expect(readFile(fake.logPath, "utf8")).resolves.toContain("inspect");
    });

    it("names the directory and data it deletes, that it cannot be undone, and the admin file it keeps", async ({
      dir,
    }) => {
      const { cwd, asked } = await resetting(dir, [false]);

      const message = asOneLine(asked.join("\n"));
      expect(message).toContain(LocalRuntime.paths(cwd).dataDir);
      expect(message).toContain(join(cwd, LocalRuntime.ADMIN_FILE));
      expect(message).toContain("every organization, user, application and setting");
      expect(message).toContain("cannot be undone");
    });

    it("fails, deleting nothing, when the person walks away", async ({ dir }) => {
      const { outcome, kept } = await resetting(dir, []);

      expect(outcome).toHaveProperty("error");
      expect(kept).toBe(true);
    });
  });

  it("reset without --force suggests the published force command in non-interactive mode", async ({
    dir: cwd,
    other,
    daemon,
  }) => {
    const fake = await fakeDocker(other, daemon);

    const result = await runCliForTest(["reset", "--cwd", cwd, "--json"], {
      PATH: `${fake.binDir}:${process.env.PATH ?? ""}`,
      DOCKER_LOG: fake.logPath,
    });

    expect(result.exitCode).toBe(3);
    const envelope = parseJson(result.stdout) as {
      status: string;
      next_commands?: string[];
    };
    expect(envelope.status).toBe("error");
    expect(envelope.next_commands).toEqual([
      expectedPublicCliCommand(`reset --force --cwd ${cwd}`),
    ]);
  });
});

/**
 * A stand-in for the `docker` command, which records what it was asked in a log.
 *
 * @param parent - The directory to make the stand-in's own directory in.
 * @param daemon - Takes over the health servers the stand-in starts, to end them with the test.
 * @param options - What the stand-in answers.
 * @returns The directory to put on the path, and the log of the calls.
 */
async function fakeDocker(
  parent: string,
  daemon: Daemons,
  options: {
    dockerAvailable?: boolean;
    existingContainerImage?: string;
    imageExists?: boolean;
    imageAvailable?: boolean;
  } = {},
): Promise<{ binDir: string; logPath: string }> {
  const binDir = join(parent, "fake-docker");
  await mkdir(binDir, { recursive: true });
  const logPath = join(binDir, "docker.log");
  const healthPidLog = daemon.pidLog();
  const dockerPath = join(binDir, "docker");
  await writeFile(
    dockerPath,
    `#!/usr/bin/env node
const childProcess = require("node:child_process");
const fs = require("node:fs");
const args = process.argv.slice(2);
fs.appendFileSync(process.env.DOCKER_LOG, JSON.stringify(args) + "\\n");
const stateDir = ${JSON.stringify(join(binDir, "containers"))};
fs.mkdirSync(stateDir, { recursive: true });
const stateFile = (name) => stateDir + "/" + name;
function startHealthServer() {
  const publishIndex = args.indexOf("--publish");
  const publish = publishIndex >= 0 ? args[publishIndex + 1] : "";
  const match = publish.match(/127\\.0\\.0\\.1:(\\d+):/);
  if (!match) return;
  const child = childProcess.spawn(process.execPath, ["-e", \`
    const http = require("node:http");
    const port = Number(process.env.FAKE_DOCKER_HEALTH_PORT);
    const server = http.createServer((req, res) => {
      if (req.url === "/readyz") {
        res.writeHead(200).end("ok");
        return;
      }
      res.writeHead(404).end();
    });
    server.listen(port, "127.0.0.1");
    process.on("SIGTERM", () => server.close(() => process.exit(0)));
    process.on("SIGINT", () => server.close(() => process.exit(0)));
  \`], {
    detached: true,
    env: { ...process.env, FAKE_DOCKER_HEALTH_PORT: match[1] },
    stdio: "ignore",
  });
  child.unref();
  fs.appendFileSync(${JSON.stringify(healthPidLog)}, String(child.pid) + "\\n");
}
if (args[0] === "version") {
  if (${options.dockerAvailable === false ? "true" : "false"}) {
    console.error("Docker daemon is not running");
    process.exit(1);
  }
  console.log("29.0.0");
  process.exit(0);
}
if (args[0] === "pull") {
  console.log(args[args.length - 1]);
  process.exit(0);
}
if (args[0] === "image" && args[1] === "inspect") {
  process.exit(${options.imageExists === true ? "0" : "1"});
}
if (args[0] === "manifest" && args[1] === "inspect") {
  process.exit(${options.imageAvailable === false ? "1" : "0"});
}
if (args[0] === "inspect") {
  const inspected = args[args.length - 1];
  if (fs.existsSync(stateFile(inspected))) {
    console.log("container-test-id true " + fs.readFileSync(stateFile(inspected), "utf8"));
    process.exit(0);
  }
  if (${options.existingContainerImage ? "true" : "false"}) {
    console.log("container-test-id true ${options.existingContainerImage ?? ""}");
    process.exit(0);
  }
  process.exit(1);
}
if (args[0] === "run") {
  const nameIndex = args.indexOf("--name");
  const migrateIndex = args.indexOf("--migrate");
  const image = migrateIndex >= 0 ? args[migrateIndex - 1] : args[args.length - 1];
  if (nameIndex >= 0) fs.writeFileSync(stateFile(args[nameIndex + 1]), image);
  startHealthServer();
  console.log("container-test-id");
  process.exit(0);
}
if (args[0] === "stop" || args[0] === "rm") {
  fs.rmSync(stateFile(args[args.length - 1]), { force: true });
  process.exit(0);
}
if (args[0] === "logs") {
  console.log("test logs");
  process.exit(0);
}
process.exit(0);
`,
  );
  await chmod(dockerPath, 0o755);
  return { binDir, logPath };
}

/**
 * A stand-in for the server binary, answering `/readyz` on the port it is told.
 *
 * @param parent - The directory to make the stand-in's own directory in.
 * @returns The path of the executable.
 */
async function fakeServerBinary(parent: string): Promise<{ binPath: string }> {
  const binDir = join(parent, "fake-server");
  await mkdir(binDir, { recursive: true });
  const binPath = join(binDir, "zitadel-server");
  await writeFile(
    binPath,
    `#!/usr/bin/env node
const http = require("node:http");
const address = process.env.NEXTGEN_SERVER_ADDRESS || ":8080";
const port = Number(address.split(":").at(-1));
const server = http.createServer((req, res) => {
  if (req.url === "/readyz") {
    res.writeHead(200).end("ok");
    return;
  }
  const env = req.url.match(/^\\/env\\/([A-Za-z_][A-Za-z0-9_]*)$/);
  if (env) {
    const value = process.env[env[1]];
    if (value === undefined) {
      res.writeHead(404).end();
      return;
    }
    res.writeHead(200).end(value);
    return;
  }
  res.writeHead(404).end();
});
server.listen(port, "127.0.0.1", () => {
  console.log("fake zitadel server listening " + port);
});
process.on("SIGTERM", () => {
  server.close(() => process.exit(0));
});
process.on("SIGINT", () => {
  server.close(() => process.exit(0));
});
`,
  );
  await chmod(binPath, 0o755);
  return { binPath };
}

/**
 * A stand-in for the server binary that exits at once, leaving another process answering `/readyz`.
 *
 * @param parent - The directory to make the stand-in's own directory in.
 * @param daemon - Takes over the process it leaves behind, to end it with the test.
 * @returns The path of the executable.
 */
async function fakeExitingServerWithForeignHealth(
  parent: string,
  daemon: Daemons,
): Promise<{ binPath: string }> {
  const binDir = join(parent, "fake-server-exit");
  await mkdir(binDir, { recursive: true });
  const healthPidLog = daemon.pidLog();
  const binPath = join(binDir, "zitadel-server");
  await writeFile(
    binPath,
    `#!/usr/bin/env node
const childProcess = require("node:child_process");
const fs = require("node:fs");
const address = process.env.NEXTGEN_SERVER_ADDRESS || ":8080";
const port = Number(address.split(":").at(-1));
const child = childProcess.spawn(process.execPath, ["-e", \`
  const http = require("node:http");
  const port = Number(process.env.FOREIGN_HEALTH_PORT);
  const server = http.createServer((req, res) => {
    if (req.url === "/readyz") {
      res.writeHead(200).end("ok");
      return;
    }
    res.writeHead(404).end();
  });
  server.listen(port, "127.0.0.1");
  process.on("SIGTERM", () => server.close(() => process.exit(0)));
\`], {
  detached: true,
  env: { ...process.env, FOREIGN_HEALTH_PORT: String(port) },
  stdio: "ignore",
});
child.unref();
fs.appendFileSync(${JSON.stringify(healthPidLog)}, String(child.pid) + "\\n");
process.exit(0);
`,
  );
  await chmod(binPath, 0o755);
  return { binPath };
}

/**
 * The image of a recorded `docker run`. It is the last argument unless the run
 * passes server arguments after it (`--migrate --user-file …` for the local
 * admin), in which case it is the argument just before them.
 */
function runImage(args: string[] | undefined): string | undefined {
  if (!args) return undefined;
  const serverArgs = args.indexOf("--migrate");
  return serverArgs > 0 ? args[serverArgs - 1] : args.at(-1);
}

async function readDockerCalls(logPath: string): Promise<string[][]> {
  return (await readFile(logPath, "utf8"))
    .trim()
    .split("\n")
    .filter(Boolean)
    .map((line) => JSON.parse(line) as string[]);
}

/**
 * Answers `/readyz` as a server that is up, or one that is not healthy, and everything else with a 404.
 *
 * @param healthy - Whether `/readyz` answers 200.
 * @returns The handler to serve.
 */
function health(healthy = true): RequestListener {
  return (req, res) => {
    if (req.url === "/readyz") {
      res.writeHead(healthy ? 200 : 503).end(healthy ? "ok" : "unhealthy");
      return;
    }
    res.writeHead(404).end();
  };
}

function runtimeFor(cwd: string, serverUrl: string): RuntimeMetadata {
  return {
    schema_version: 1,
    backend: "docker",
    container_name: LocalRuntime.containerName(cwd),
    container_id: "container-test-id",
    image: "ghcr.io/zitadel/nextgen:test",
    port: Number(new URL(serverUrl).port),
    server_url: serverUrl,
    data_dir: LocalRuntime.paths(cwd).dataDir,
    created_at: "2026-06-09T00:00:00.000Z",
    cli_version: "0.0.0-test",
  };
}

async function expectedDefaultImage(): Promise<string> {
  const pkg = JSON.parse(
    await readFile(new URL("../../../../../package.json", import.meta.url), "utf8"),
  ) as { version: string };
  return LocalRuntime.imageFor(pkg.version);
}

async function childEnv(serverUrl: string, name: string): Promise<string | undefined> {
  const response = await fetch(`${serverUrl}/env/${name}`);
  return response.status === 200 ? response.text() : undefined;
}
