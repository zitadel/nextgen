import { join } from "node:path";
import { parseEnv } from "node:util";

import { SERVER } from "@/constants";
import type { Scaffold } from "@/lib/zitadel";
import type { ZitadelClient } from "@/lib/backend";
import { File, type Folder } from "@/lib/folder";
import { sameLocalServer } from "@/lib/host";
import { stableStringify } from "@/lib/json";

import { EnvFile } from "./env-file";
import { ProjectError } from "./errors";
import { Gitignore, type GitignoreRule } from "./gitignore";
import {
  configuredMcpUrl,
  isMcpConfig,
  MCP_CONFIG_FILE,
  mcpEndpointOf,
  upsertMcpServer,
} from "./mcp-client";
import { ProjectConfig } from "./project-config";
import { ProjectSecret, type ProjectSecretData } from "./project-secret";
import { SecretFile } from "./secret-file";
import {
  planStarterConfig,
  type StarterChoices,
  takesSignupPolicy,
  writeStarterConfig,
} from "./starter-config";
import { SecretPath } from "./secret-path";

/**
 * A project on disk, and the one way into everything the CLI keeps in it: the
 * committed `zitadel.json`, the local `.zitadel/secret`, the managed `.env`
 * files and the root `.gitignore` rules that keep them out of version control.
 *
 * What is known without a directory (whether a path is secret, what an
 * environment's file is called) is on the class itself; what is read from one
 * is on an instance, made with {@link Project.at}.
 */
export class Project {
  /** The project's folder, which every file the CLI keeps in the project is confined to. */
  readonly folder: Folder;

  /**
   * @param folder - The project's folder.
   */
  private constructor(folder: Folder) {
    this.folder = folder;
  }

  /**
   * The project's directory, for what needs the path itself: a printed path, a spawned process.
   *
   * @returns The folder's root path.
   */
  get cwd(): string {
    return this.folder.rootDir;
  }

  /**
   * The project in a folder.
   *
   * @param folder - The project's folder.
   * @returns The project.
   */
  static at(folder: Folder): Project {
    return new Project(folder);
  }

  /**
   * Whether a path must never be committed: a `.zitadel/secret`, anything
   * under `.zitadel/local/`, or an `.env*` file other than `.env.example`.
   * Matched without regard to case, since `.ENV` is the same file as `.env` on
   * macOS and Windows.
   *
   * @param path - A path from the project's root, with `/` as the separator.
   * @returns `true` when it must stay out of version control.
   */
  static isSecret(path: string): boolean {
    return new SecretPath(path).isSecret();
  }

  /**
   * Whether a path is under `.zitadel/local/`, at any depth, where the local
   * server keeps its admin credential and data.
   *
   * @param path - A path from the project's root, with `/` as the separator.
   * @returns `true` when it is part of the local runtime.
   */
  static isLocalRuntime(path: string): boolean {
    return new SecretPath(path).isLocalRuntime();
  }

  /**
   * The file an environment's project id and secrets live in:
   * `.env.<name>.local`, which a person writes and a prompt's answer is saved
   * to.
   *
   * @param name - The environment.
   * @returns The file's name, in the project's root.
   */
  static envFileName(name: string): string {
    return EnvFile.nameFor(name);
  }

  /**
   * What `eject` renames an env file to, keeping the secrets it holds beside
   * the app rather than deleting them.
   *
   * @param path - The env file.
   * @param stamp - When it was ejected, as a name can hold it.
   * @returns The backup's path.
   */
  static ejectedBackup(path: string, stamp: string): string {
    return EnvFile.backupOf(path, stamp);
  }

  /**
   * One `key=value` line of an env file, quoted as much as it needs to read
   * back exactly.
   *
   * @param key - The variable.
   * @param value - Its value.
   * @returns The line, without its line break.
   * @throws {@link ProjectError} When the value has a line break, or no
   *   quoting reads it back unchanged.
   */
  static envLine(key: string, value: string): string {
    return EnvFile.line(key, value);
  }

  /**
   * A managed env file, written at `0600` through the one writer.
   *
   * @param path - The file's path.
   * @returns The file.
   */
  static envFile(path: string): EnvFile {
    return new EnvFile(path);
  }

  /**
   * What the root `.gitignore` must hold, so the files the CLI writes stay out
   * of version control.
   *
   * @param rules - The rules to hold it to; those of the files the CLI writes
   *   when left out.
   * @returns The rules, and what it takes to meet them.
   */
  static gitignore(rules?: ReadonlyArray<GitignoreRule>): Gitignore {
    return new Gitignore(rules);
  }

  /**
   * Re-asserts a file's mode after a write, warning instead of failing when the
   * filesystem cannot apply it. The only place the CLI calls `chmod` after a
   * write.
   *
   * @param path - The file.
   * @param mode - The mode it must have.
   */
  static lockDown(path: string, mode: number): Promise<void> {
    return SecretFile.enforceMode(path, mode);
  }

  /**
   * Whether the project has been initialized, that is, a committed
   * `zitadel.json` exists. Decides whether `project create` should run or skip.
   *
   * @returns `true` when the file exists.
   */
  hasConfig(): Promise<boolean> {
    return ProjectConfig.exists(this.folder);
  }

  /**
   * Reads `zitadel.json`.
   *
   * @returns The project's configuration.
   * @throws {@link ProjectError} When there is no `zitadel.json`.
   */
  config(): Promise<ProjectConfig> {
    return ProjectConfig.read(this.folder);
  }

  /**
   * Reads `zitadel.json`, or answers as an empty one when it cannot be read,
   * for a caller that has a fallback of its own.
   *
   * @returns The project's configuration, empty when it cannot be read.
   */
  async configOrEmpty(): Promise<ProjectConfig> {
    return this.config().catch(() => {
      return new ProjectConfig();
    });
  }

  /**
   * The server the project's credential is sent to: `zitadel.json`'s `server`, else the default.
   * Setup records the server beside the credential in `.env.development.local`, which is never
   * committed, so when that file names another server the committed `zitadel.json` is not trusted
   * with the credential. `localhost`, `127.0.0.1` and `[::1]` count as one server, and the address
   * the file records is the one returned: another spelling can reach a different program on this
   * machine. A project whose file records no server reads as before.
   *
   * @returns The server's origin.
   * @throws {@link ProjectError} When there is no `zitadel.json`.
   * @throws {@link ProjectError} `E_VALIDATION` when `.env.development.local` records another server.
   */
  async server(): Promise<string> {
    const configured = (await this.config()).server ?? SERVER;
    const file = EnvFile.nameFor("development");
    const text = await File.of(join(this.folder.rootDir, file)).readIfExists();
    const recorded = text === undefined ? undefined : parseEnv(text).ZITADEL_URL || undefined;
    if (recorded !== undefined && !sameLocalServer(recorded, configured)) {
      throw new ProjectError(
        `zitadel.json names server ${configured} but ${file} records ${recorded}, so the project's credential is not sent`,
        {
          code: "E_VALIDATION",
          reason: "project-server-mismatch",
          details: { file, configured, recorded },
        },
      );
    }
    return recorded?.replace(/\/+$/, "") ?? configured;
  }

  /**
   * Whether local secret material is present. Gates commands that need
   * credentials, and signals that secrets were already pulled.
   *
   * @returns `true` when `.zitadel/secret` exists.
   */
  hasSecret(): Promise<boolean> {
    return ProjectSecret.exists(this.folder);
  }

  /**
   * Reads and validates `.zitadel/secret`.
   *
   * @returns The secret.
   * @throws {@link ProjectError} When there is none.
   * @throws {Error} When it lacks a required field.
   */
  secret(): Promise<ProjectSecret> {
    return ProjectSecret.read(this.folder);
  }

  /**
   * Writes `.zitadel/secret` from credentials held elsewhere, to restore a lost file.
   *
   * @param data - What the file should hold.
   */
  writeSecret(data: ProjectSecretData): Promise<void> {
    return new ProjectSecret(this.folder, data).write();
  }

  /**
   * Writes `zitadel.json`, the committed record of the project, refusing to
   * replace one that is there.
   *
   * @param data - What the file holds.
   * @throws `EEXIST` when there is a `zitadel.json` already.
   */
  async writeConfig(data: Readonly<Record<string, unknown>>): Promise<void> {
    await this.folder.writeText("zitadel.json", `${stableStringify(data)}\n`, {
      exclusive: true,
    });
  }

  /**
   * Appends to the root `.gitignore` what keeps the files the CLI writes out of
   * version control, creating the file when there is none. Nothing already
   * there is moved or removed.
   *
   * @returns The entries appended; empty when the file already kept them out.
   */
  async ignoreSecrets(): Promise<ReadonlyArray<string>> {
    const existing = (await this.folder.readIfExists(".gitignore")) ?? "";
    const missing = Project.gitignore().entriesToAppend(existing);
    if (missing.length > 0) {
      const prefix = existing.length > 0 && !existing.endsWith("\n") ? "\n" : "";
      await this.folder.writeText(".gitignore", `${existing}${prefix}${missing.join("\n")}\n`);
    }
    return missing;
  }

  /**
   * Names the project's MCP endpoint in the root `.mcp.json`, so a coding agent
   * started in the project is connected to it. The file holds no secret: the
   * client reads the bearer from `.zitadel/secret`. A file that already names
   * the endpoint, or that is no JSON object, stays as it is.
   *
   * @param server - The server the project is on.
   * @param projectId - The project's id.
   * @param residency - The residency the project was created in, if any.
   * @returns Whether the file was written; `false` for a server with no
   *   endpoint, or a file that stays as it is.
   */
  async connectMcpClient(
    server: string,
    projectId: string,
    residency: string | undefined,
  ): Promise<boolean> {
    const url = mcpEndpointOf(server, projectId, residency);
    if (url === undefined) {
      return false;
    }
    const existing = await this.folder.readIfExists(MCP_CONFIG_FILE);
    const updated = upsertMcpServer(existing, url);
    if (updated === existing) {
      return false;
    }
    await this.folder.writeText(MCP_CONFIG_FILE, updated);
    return true;
  }

  /**
   * Why the root `.mcp.json` connects no agent to this project, when
   * {@link connectMcpClient} left the file as it is: its `zitadel` server
   * names another endpoint, or the file cannot be read.
   *
   * @param server - The server the project is on.
   * @param projectId - The project's id.
   * @param residency - The residency the project was created in, if any.
   * @returns The project's own endpoint, with the other one the file names, or
   *   without one when the file is no JSON object of MCP servers; `undefined`
   *   when it names the project's, or the server has no endpoint.
   */
  async unconnectedMcpClient(
    server: string,
    projectId: string,
    residency: string | undefined,
  ): Promise<{ configured: string | undefined; own: string } | undefined> {
    const own = mcpEndpointOf(server, projectId, residency);
    if (own === undefined) {
      return undefined;
    }
    const source = await this.folder.readIfExists(MCP_CONFIG_FILE);
    if (!isMcpConfig(source)) {
      return { configured: undefined, own };
    }
    const configured = configuredMcpUrl(source);
    return configured === undefined || configured === own ? undefined : { configured, own };
  }

  /**
   * Plans the configuration a new project starts from under `.zitadel/`
   * against what the folder already has, writing nothing, so a file it would
   * replace is refused before anything is created on a server.
   *
   * @param choices - What to scaffold.
   * @param signupPolicy - Whether the project gets the default sign-up
   *   policy; false for a server that does not take the policy yet.
   * @returns The configuration, and the change that writes it.
   * @throws `FileExistsError` For the first file it would replace.
   */
  planStarterConfig(choices: StarterChoices, signupPolicy = true): Promise<Scaffold> {
    return planStarterConfig(this.cwd, choices, signupPolicy);
  }

  /**
   * Writes a planned starter configuration and the README of each directory,
   * replacing nothing.
   *
   * @param scaffold - What {@link planStarterConfig} planned.
   * @param prose - Spells the commands a README names for the running CLI.
   * @returns The project-relative paths written.
   */
  writeStarterConfig(
    scaffold: Scaffold,
    prose: (text: string) => string,
  ): Promise<ReadonlyArray<string>> {
    return writeStarterConfig(this.cwd, scaffold, prose);
  }

  /**
   * Whether a server takes the sign-up policy the starter configuration holds.
   *
   * @param client - A client holding the project's secret.
   * @param projectId - The project.
   * @param signal - Aborts the request.
   * @returns `false` only for a server that does not know the policy.
   */
  static takesSignupPolicy(
    client: ZitadelClient,
    projectId: string,
    signal: AbortSignal,
  ): Promise<boolean> {
    return takesSignupPolicy(client, projectId, signal);
  }
}
