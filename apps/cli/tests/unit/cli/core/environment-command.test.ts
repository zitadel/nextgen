import { writeFile } from "node:fs/promises";
import { join } from "node:path";

import { password, text } from "@clack/prompts";
import { Config } from "@oclif/core";
import { describe, expect, vi } from "vitest";

import { it } from "@tests/fixtures";

import { connectionOf, REQUEST_TIMEOUT_MS } from "@/lib/backend/client";
import type { ZitadelClient } from "@/lib/backend";
import { CREDENTIALS } from "@/cli/core";
import { EnvironmentCommand, PreviewCommand } from "@/cli/core";
import type { ConnectOptions } from "@/cli/core";
import { cliPackageRoot } from "@tests/helpers/oclif-build";
import { asTerminal } from "@tests/fixtures/terminal";
import { Previewable } from "@/cli/core/previewable";
import { ServerCommand } from "@/cli/commands/server-command";
import { OnAProject } from "@/cli/commands/on-a-project";
import { HOME_PROJECT_ID } from "@/cli/core/credentials";
import { ZitadelRuntime } from "@/lib/server";
import { SignInStore, signInsPath } from "@/lib/sign-in/store";
import { telemetryConfigDir } from "@/lib/telemetry/identity";
import { aSignIn } from "@tests/helpers/sign-in";

vi.mock("@clack/prompts", async () => (await import("@tests/helpers/clack")).clackDouble());

/** Connects with the project secret, the default credential. */
class ProjectProbe extends ServerCommand(EnvironmentCommand) {
  protected async execute(): Promise<never> {
    throw new Error("unused");
  }

  override log(): void {}

  async probe() {
    const { flags } = await this.parse(ProjectProbe);
    await this.toMeta(flags);
    return { connection: await this.connect(), telemetry: this.describe() };
  }
}

/** Connects as a project command does, which takes `--project` and may act as you. */
class OnAProjectProbe extends OnAProject(ServerCommand(EnvironmentCommand)) {
  protected async execute(): Promise<never> {
    throw new Error("unused");
  }

  override log(): void {}

  async probe() {
    const { flags } = await this.parse(OnAProjectProbe);
    await this.toMeta(flags);
    return {
      connection: await this.connect({ prompt: false }),
      source: this.meta.source,
      telemetry: this.describe(),
    };
  }
}

/** Connects as a resource command that changes its project does: it takes `--project` and has a dry run. */
class ChangingProbe extends OnAProject(Previewable(ServerCommand(EnvironmentCommand))) {
  protected async preview(): Promise<never> {
    throw new Error("unused");
  }

  protected async apply(): Promise<never> {
    throw new Error("unused");
  }

  override log(): void {}

  async probe() {
    const { flags } = await this.parse(ChangingProbe);
    await this.toMeta(flags);
    return { connection: await this.connect({ prompt: false }), source: this.meta.source };
  }
}

/** Connects with the project secret as a command that changes something does, so it has a dry run. */
class DryRunProbe extends Previewable(ServerCommand(EnvironmentCommand)) {
  protected async preview(): Promise<never> {
    throw new Error("unused");
  }

  protected async apply(): Promise<never> {
    throw new Error("unused");
  }

  async probe() {
    const { flags } = await this.parse(DryRunProbe);
    await this.toMeta(flags);
    return { connection: await this.connect() };
  }
}

/** Connects with the options it is given, as a best-effort probe does. */
class OptionedProbe extends ServerCommand(EnvironmentCommand) {
  protected async execute(): Promise<never> {
    throw new Error("unused");
  }

  async probe(options: ConnectOptions) {
    const { flags } = await this.parse(OptionedProbe);
    await this.toMeta(flags);
    return this.connect(options);
  }
}

/** Connects more than once, as a command that probes before it works does. */
class RepeatedProbe extends ServerCommand(EnvironmentCommand) {
  protected async execute(): Promise<never> {
    throw new Error("unused");
  }

  async probe(...asked: ReadonlyArray<{ timeoutMs?: number; prompt?: boolean }>) {
    const { flags } = await this.parse(RepeatedProbe);
    await this.toMeta(flags);
    const opened = [];
    for (const options of asked) {
      opened.push(await this.connect(options).catch((error: unknown) => error));
    }
    return opened;
  }
}

/** A service as the backend builds one: from the client and the project's id. */
class Built {
  /** The client the service was built from. */
  readonly client: ZitadelClient;

  /** The project the service was built for. */
  readonly projectId: string;

  /**
   * @param client - The client the service talks through.
   * @param projectId - The project it acts on.
   */
  constructor(client: ZitadelClient, projectId: string) {
    this.client = client;
    this.projectId = projectId;
  }
}

/** Builds services and names the project the way a command's question does. */
class ServiceProbe extends ServerCommand(EnvironmentCommand) {
  protected async execute(): Promise<never> {
    throw new Error("unused");
  }

  /**
   * Builds a service and names the project.
   *
   * @returns What was built and the connection it was built on.
   */
  async probe() {
    const { flags } = await this.parse(ServiceProbe);
    await this.toMeta(flags);
    const connection = await this.connect();

    return {
      connection,
      plain: await this.service(Built),
      phrase: await this.projectOnServer(),
    };
  }
}

/** Declares the preview token instead, as `zitadel preview` will. */
class PreviewProbe extends ServerCommand(EnvironmentCommand) {
  static override credential = "preview" as const;

  protected async execute(): Promise<never> {
    throw new Error("unused");
  }

  override log(): void {}

  async probe() {
    const { flags } = await this.parse(PreviewProbe);
    await this.toMeta(flags);
    return { connection: await this.connect(), telemetry: this.describe() };
  }
}

/** A real preview command's base, connecting as `preview list` does. */
class PreviewCommandProbe extends ServerCommand(PreviewCommand) {
  protected async execute(): Promise<never> {
    throw new Error("unused");
  }

  async probe() {
    const { flags } = await this.parse(PreviewCommandProbe);
    await this.toMeta(flags);
    return { connection: await this.connect() };
  }
}

/** Exposes the scope the base class derives from the resolution. */
class SelectorProbe extends ServerCommand(EnvironmentCommand) {
  protected async execute(): Promise<never> {
    throw new Error("unused");
  }

  async probe() {
    const { flags } = await this.parse(SelectorProbe);
    await this.toMeta(flags);
    return { scope: this.scope() };
  }
}

/** A command that edits files only, so it resolves no environment. */
class FilesOnlyProbe extends ServerCommand(EnvironmentCommand) {
  protected async execute(): Promise<never> {
    throw new Error("unused");
  }

  async probe() {
    const { flags } = await this.parse(FilesOnlyProbe);
    await this.toMeta(flags, { environment: false });
    return { scope: this.scope() };
  }
}

const config = await Config.load(cliPackageRoot);

async function envFile(dir: string, contents: string): Promise<string> {
  const file = join(dir, "staging.env");
  await writeFile(file, contents);
  return file;
}

const URL_AND_PROJECT = "ZITADEL_URL=https://staging.example\nZITADEL_PROJECT_ID=proj_staging\n";

describe("the credentials", () => {
  it("name the variable each one is read from", () => {
    expect(CREDENTIALS).toEqual({
      project: "ZITADEL_PROJECT_SECRET",
      preview: "ZITADEL_PUBLISHABLE_KEY",
    });
  });
});

describe("EnvironmentCommand.service", () => {
  it("builds the service from the connection's client and the project's id", async ({ dir }) => {
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PROJECT_SECRET=sk_staging\n`);

    const { connection, plain } = await new ServiceProbe(
      ["--cwd", dir, "--env-file", file],
      config,
    ).probe();

    expect(plain.client).toBe(connection.client);
    expect(plain.projectId).toBe("proj_staging");
  });
});

describe("EnvironmentCommand.projectOnServer", () => {
  it("names the project and the server without its scheme", async ({ dir }) => {
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PROJECT_SECRET=sk_staging\n`);

    const { phrase } = await new ServiceProbe(["--cwd", dir, "--env-file", file], config).probe();

    expect(phrase).toBe("project proj_staging on staging.example");
  });
});

describe("EnvironmentCommand.connect", () => {
  it("authenticates with the project secret unless the command says otherwise", async ({ dir }) => {
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PROJECT_SECRET=sk_staging\n`);

    const { connection } = await new ProjectProbe(
      ["--cwd", dir, "--env-file", file],
      config,
    ).probe();

    expect([connection.projectId, connection.server]).toEqual([
      "proj_staging",
      "https://staging.example",
    ]);
  });

  it("opens one connection however the same options were written", async ({ dir }) => {
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PROJECT_SECRET=sk_staging\n`);

    const opened = await new RepeatedProbe(["--cwd", dir, "--env-file", file], config).probe(
      { timeoutMs: 1000, prompt: false },
      { prompt: false, timeoutMs: 1000 },
    );

    expect(opened[0]).toBe(opened[1]);
  });

  it("gives a probe's connection the deadline it asked for, so its request is given up on", async ({
    dir,
  }) => {
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PROJECT_SECRET=sk_staging\n`);

    const connection = await new OptionedProbe(["--cwd", dir, "--env-file", file], config).probe({
      prompt: false,
      timeoutMs: 1500,
    });

    expect(connectionOf(connection.client).timeoutMs).toBe(1500);
  });

  it("leaves a connection nobody hurried on the default deadline", async ({ dir }) => {
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PROJECT_SECRET=sk_staging\n`);

    const connection = await new OptionedProbe(["--cwd", dir, "--env-file", file], config).probe(
      {},
    );

    expect(connectionOf(connection.client).timeoutMs).toBe(REQUEST_TIMEOUT_MS);
  });

  it("forgets a connection that failed, so a second attempt is made", async ({ dir }) => {
    const file = await envFile(dir, URL_AND_PROJECT);

    const opened = await new RepeatedProbe(["--cwd", dir, "--env-file", file], config).probe(
      { prompt: false },
      { prompt: false },
    );

    expect(opened[0]).not.toBe(opened[1]);
    expect(opened[0]).toMatchObject({ code: "E_VALIDATION" });
    expect(opened[1]).toMatchObject({ code: "E_VALIDATION" });
  });

  it("names the variable when the credential is missing", async ({ dir }) => {
    const file = await envFile(dir, URL_AND_PROJECT);

    await expect(
      new ProjectProbe(["--cwd", dir, "--env-file", file], config).probe(),
    ).rejects.toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringContaining("ZITADEL_PROJECT_SECRET"),
    });
  });

  it("never asks for a missing value on a dry run, even on a terminal", async ({ dir }) => {
    const file = await envFile(dir, URL_AND_PROJECT);

    await expect(
      asTerminal(() =>
        new DryRunProbe(["--cwd", dir, "--env-file", file, "--dry-run"], config).probe(),
      ),
    ).rejects.toMatchObject({ code: "E_VALIDATION" });
    expect(vi.mocked(text)).not.toHaveBeenCalled();
  });

  it("does not fall back to the preview token for the project secret", async ({ dir }) => {
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PUBLISHABLE_KEY=preview_staging\n`);

    await expect(
      new ProjectProbe(["--cwd", dir, "--env-file", file], config).probe(),
    ).rejects.toMatchObject({ message: expect.stringContaining("ZITADEL_PROJECT_SECRET") });
  });

  it("does not fall back to the project secret for the preview token", async ({ dir }) => {
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PROJECT_SECRET=sk_staging\n`);

    await expect(
      new PreviewProbe(["--cwd", dir, "--env-file", file], config).probe(),
    ).rejects.toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringContaining("ZITADEL_PUBLISHABLE_KEY"),
    });
  });

  it("connects with the preview token when that is the credential declared", async ({ dir }) => {
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PUBLISHABLE_KEY=preview_staging\n`);

    const { connection } = await new PreviewProbe(
      ["--cwd", dir, "--env-file", file],
      config,
    ).probe();

    expect(connection.projectId).toBe("proj_staging");
  });

  it("names the server when there is none", async ({ dir }) => {
    const file = await envFile(dir, "ZITADEL_PROJECT_ID=proj_staging\nZITADEL_PROJECT_SECRET=sk\n");

    await expect(
      new ProjectProbe(["--cwd", dir, "--env-file", file], config).probe(),
    ).rejects.toMatchObject({ message: expect.stringContaining("ZITADEL_URL") });
  });

  it("records the credential kind and that a file was used, never its name", async ({ dir }) => {
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PUBLISHABLE_KEY=preview_staging\n`);

    const { telemetry } = await new PreviewProbe(
      ["--cwd", dir, "--env-file", file],
      config,
    ).probe();

    expect(telemetry).toEqual({
      credential: "preview",
      has_env_file: true,
    });
  });

  it("records that no file was used when there was none", async ({ dir }) => {
    await writeFile(
      join(dir, ".env.development.local"),
      `${URL_AND_PROJECT}ZITADEL_PROJECT_SECRET=sk\n`,
    );

    const { telemetry } = await new ProjectProbe(["--cwd", dir], config).probe();

    expect(telemetry).toEqual({
      credential: "project",
      has_env_file: false,
    });
  });
});

describe("EnvironmentCommand.scope", () => {
  it("is empty when no selector flag was passed", async () => {
    const { scope } = await new SelectorProbe([], config).probe();

    expect(scope).toEqual({});
  });

  it("reflects --cwd, which the other flags resolve against", async ({ dir }) => {
    const { scope } = await new SelectorProbe(["--cwd", dir], config).probe();

    expect(scope).toEqual({ cwd: dir });
  });

  it("reflects a non-default --env", async ({ dir }) => {
    const { scope } = await new SelectorProbe(["--cwd", dir, "--env", "staging"], config).probe();

    expect(scope).toEqual({ cwd: dir, env: "staging" });
  });

  it("reflects --env-file in place of the environment's name", async ({ dir }) => {
    const file = await envFile(dir, URL_AND_PROJECT);

    const { scope } = await new SelectorProbe(["--cwd", dir, "--env-file", file], config).probe();

    expect(scope).toEqual({ cwd: dir, envFile: file });
  });

  it("keeps only --cwd in a command that resolved no environment", async ({ dir }) => {
    const { scope } = await new FilesOnlyProbe(["--cwd", dir], config).probe();

    expect(scope).toEqual({ cwd: dir });
  });

  it("reflects --server as the resolved origin", async ({ dir }) => {
    const { scope } = await new SelectorProbe(
      ["--cwd", dir, "--server", "https://staging.example"],
      config,
    ).probe();

    expect(scope).toEqual({ cwd: dir, server: "https://staging.example" });
  });
});

describe("PreviewCommand.connect", () => {
  it("fails on a terminal rather than asking for a missing preview token", async ({ dir }) => {
    const file = await envFile(dir, URL_AND_PROJECT);

    await expect(
      asTerminal(() => new PreviewCommandProbe(["--cwd", dir, "--env-file", file], config).probe()),
    ).rejects.toMatchObject({ code: "E_VALIDATION" });
    expect(text).not.toHaveBeenCalled();
    expect(password).not.toHaveBeenCalled();
  });
});

/**
 * Keeps the run's sign-ins in the test's own config home, where `zitadel login`
 * would keep them.
 *
 * @param dir - The test's directory.
 * @returns Where the sign-ins are kept.
 */
function signInsIn(dir: string): SignInStore {
  vi.stubEnv("XDG_CONFIG_HOME", dir);
  const configDir = telemetryConfigDir({ XDG_CONFIG_HOME: dir });
  if (configDir === undefined) {
    throw new Error("the test's config home does not resolve");
  }
  return new SignInStore(signInsPath(configDir));
}

/** What a connection authenticates with. */
function tokenOf(connection: { client: ZitadelClient }): string | undefined {
  return connectionOf(connection.client).token;
}

describe("a command that takes --project", () => {
  it("uses the folder's secret for the folder's project, even once you signed in", async ({
    dir,
  }) => {
    await signInsIn(dir).write("https://staging.example", aSignIn({ access_token: "person_1" }));
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PROJECT_SECRET=sk_staging\n`);

    const { connection } = await new OnAProjectProbe(
      ["--cwd", dir, "--env-file", file],
      config,
    ).probe();

    expect([connection.projectId, tokenOf(connection), connection.asYou]).toEqual([
      "proj_staging",
      "sk_staging",
      undefined,
    ]);
  });

  it("uses the folder's secret when --project names the folder's own project", async ({ dir }) => {
    await signInsIn(dir).write("https://staging.example", aSignIn({ access_token: "person_1" }));
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PROJECT_SECRET=sk_staging\n`);

    const { connection } = await new OnAProjectProbe(
      ["--cwd", dir, "--env-file", file, "--project", "proj_staging"],
      config,
    ).probe();

    expect(tokenOf(connection)).toBe("sk_staging");
  });

  it("acts as you on another project, and never sends it the folder's secret", async ({ dir }) => {
    await signInsIn(dir).write("https://staging.example", aSignIn({ access_token: "person_1" }));
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PROJECT_SECRET=sk_staging\n`);

    const { connection, telemetry } = await new OnAProjectProbe(
      ["--cwd", dir, "--env-file", file, "--project", "proj_other"],
      config,
    ).probe();

    expect([connection.projectId, connection.server, tokenOf(connection)]).toEqual([
      "proj_other",
      "https://staging.example",
      "person_1",
    ]);
    expect(connection.asYou).toBe(true);
    expect(telemetry).toEqual({ credential: "person", has_env_file: true });
  });

  it("acts as you on the folder's project when the folder holds no secret", async ({ dir }) => {
    await signInsIn(dir).write("https://staging.example", aSignIn({ access_token: "person_1" }));
    const file = await envFile(dir, URL_AND_PROJECT);

    const { connection } = await new OnAProjectProbe(
      ["--cwd", dir, "--env-file", file],
      config,
    ).probe();

    expect([connection.projectId, tokenOf(connection)]).toEqual(["proj_staging", "person_1"]);
  });

  it("refuses to read as you where nothing names a project, never reading the platform unasked", async ({
    dir,
  }) => {
    await signInsIn(dir).write("https://staging.example", aSignIn({ access_token: "person_1" }));

    await expect(
      new OnAProjectProbe(["--cwd", dir, "--server", "https://staging.example"], config).probe(),
    ).rejects.toMatchObject({
      code: "E_VALIDATION",
      message:
        "Nothing names the project on https://staging.example, and acting as you needs a project you name",
      hint: expect.stringContaining("--project proj_platform"),
    });
  });

  it("reads the platform as you on the cloud once --project names it", async ({ dir }) => {
    await signInsIn(dir).write(ZitadelRuntime.DEFAULT, aSignIn({ access_token: "person_1" }));

    const { connection } = await new OnAProjectProbe(
      ["--cwd", dir, "--project", HOME_PROJECT_ID],
      config,
    ).probe();

    expect([connection.projectId, connection.server]).toEqual([
      HOME_PROJECT_ID,
      ZitadelRuntime.DEFAULT,
    ]);
  });

  it("names the cloud as the run's server for --project in a folder that names none", async ({
    dir,
  }) => {
    await signInsIn(dir).write(ZitadelRuntime.DEFAULT, aSignIn({ access_token: "person_1" }));

    const { source } = await new OnAProjectProbe(
      ["--cwd", dir, "--project", "proj_other"],
      config,
    ).probe();

    expect(source).toBe(ZitadelRuntime.DEFAULT);
  });

  it("never sends a sign-in kept for another server", async ({ dir }) => {
    await signInsIn(dir).write("https://elsewhere.example", aSignIn());
    const file = await envFile(dir, URL_AND_PROJECT);

    await expect(
      new OnAProjectProbe(["--cwd", dir, "--env-file", file], config).probe(),
    ).rejects.toMatchObject({ message: expect.stringContaining("ZITADEL_PROJECT_SECRET") });
  });

  it("refuses a project --project names when nobody signed in", async ({ dir }) => {
    signInsIn(dir);
    const file = await envFile(dir, `${URL_AND_PROJECT}ZITADEL_PROJECT_SECRET=sk_staging\n`);

    await expect(
      new OnAProjectProbe(
        ["--cwd", dir, "--env-file", file, "--project", "proj_other"],
        config,
      ).probe(),
    ).rejects.toMatchObject({
      code: "E_CREDENTIAL_MISSING",
      message:
        "You are not signed in to https://staging.example, so proj_other cannot be acted on as you",
    });
  });

  it("still asks for the folder's secret when nobody signed in", async ({ dir }) => {
    signInsIn(dir);
    const file = await envFile(dir, URL_AND_PROJECT);

    await expect(
      new OnAProjectProbe(["--cwd", dir, "--env-file", file], config).probe(),
    ).rejects.toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringContaining("ZITADEL_PROJECT_SECRET"),
    });
  });
});

describe("a command that changes its project and takes --project", () => {
  it("acts as you on the project --project names", async ({ dir }) => {
    await signInsIn(dir).write("https://staging.example", aSignIn({ access_token: "person_1" }));
    const file = await envFile(dir, URL_AND_PROJECT);

    const { connection } = await new ChangingProbe(
      ["--cwd", dir, "--env-file", file, "--project", "proj_staging"],
      config,
    ).probe();

    expect([connection.projectId, tokenOf(connection), connection.asYou]).toEqual([
      "proj_staging",
      "person_1",
      true,
    ]);
  });

  it("asks for the folder's secret rather than act as you on a project only the folder names", async ({
    dir,
  }) => {
    await signInsIn(dir).write("https://staging.example", aSignIn({ access_token: "person_1" }));
    const file = await envFile(dir, URL_AND_PROJECT);

    await expect(
      new ChangingProbe(["--cwd", dir, "--env-file", file], config).probe(),
    ).rejects.toMatchObject({
      code: "E_VALIDATION",
      message: expect.stringContaining("ZITADEL_PROJECT_SECRET"),
    });
  });

  it("refuses to change the platform unless --project names it", async ({ dir }) => {
    await signInsIn(dir).write(ZitadelRuntime.DEFAULT, aSignIn({ access_token: "person_1" }));

    await expect(new ChangingProbe(["--cwd", dir], config).probe()).rejects.toMatchObject({
      code: "E_VALIDATION",
      message: `Nothing names the project on ${ZitadelRuntime.DEFAULT}, and acting as you needs a project you name`,
    });
  });

  it("changes the platform as you once --project names it, on the cloud", async ({ dir }) => {
    await signInsIn(dir).write(ZitadelRuntime.DEFAULT, aSignIn({ access_token: "person_1" }));

    const { connection, source } = await new ChangingProbe(
      ["--cwd", dir, "--project", HOME_PROJECT_ID],
      config,
    ).probe();

    expect([connection.projectId, connection.server, source]).toEqual([
      HOME_PROJECT_ID,
      ZitadelRuntime.DEFAULT,
      ZitadelRuntime.DEFAULT,
    ]);
  });

  it("takes the stored token on a dry run rather than refresh it, so it sends nothing", async ({
    dir,
  }) => {
    await signInsIn(dir).write(
      "https://staging.example",
      aSignIn({ access_token: "stale_1", access_token_expires_at: "2020-01-01T00:00:00.000Z" }),
    );
    const file = await envFile(dir, URL_AND_PROJECT);

    const { connection } = await new ChangingProbe(
      ["--cwd", dir, "--env-file", file, "--project", "proj_other", "--dry-run"],
      config,
    ).probe();

    expect(tokenOf(connection)).toBe("stale_1");
  });
});

describe("a read as you on the platform", () => {
  it("names the cloud as the run's server where nothing names one", async ({ dir }) => {
    await signInsIn(dir).write(ZitadelRuntime.DEFAULT, aSignIn({ access_token: "person_1" }));

    const { source } = await new OnAProjectProbe(
      ["--cwd", dir, "--project", HOME_PROJECT_ID],
      config,
    ).probe();

    expect(source).toBe(ZitadelRuntime.DEFAULT);
  });
});
