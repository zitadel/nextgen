import { randomBytes } from "node:crypto";
import { chmod, mkdir, readFile, rename, rm, writeFile } from "node:fs/promises";
import { dirname, join } from "node:path";

import { ZitadelError } from "@/lib/errors";
import { telemetryConfigDir } from "@/lib/telemetry/identity";

/** The project `zitadel project use` chose, and the server it is on. */
export type ChosenProject = Readonly<{
  /** The server's origin. */
  server: string;
  project_id: string;
  /** ISO 8601. */
  chosen_at: string;
}>;

type DefaultProjectFile = {
  version: 1;
  project: ChosenProject;
};

/**
 * The project a person chose to act on by default with `zitadel project use`,
 * as `gcloud config set project` keeps one: one per machine and person, in the
 * CLI's config directory beside the sign-ins, never in a project tree. It is
 * the last place a project command looks for its project, after `--project`,
 * the process environment and the folder's own files, so a folder linked to a
 * project always acts on that one.
 */
export class DefaultProject {
  private readonly path: string;

  private constructor(path: string) {
    this.path = path;
  }

  /**
   * The default project of the person running the CLI.
   *
   * @param env - The run's environment, which says where the config directory is.
   * @returns The default project, or undefined when the machine has no config directory.
   */
  static of(env: NodeJS.ProcessEnv): DefaultProject | undefined {
    const dir = telemetryConfigDir(env);
    return dir === undefined ? undefined : new DefaultProject(join(dir, "project.json"));
  }

  /**
   * The default project of the person running the CLI, where one must be kept.
   *
   * @param env - The run's environment, which says where the config directory is.
   * @returns The default project.
   * @throws {ZitadelError} When the machine has no config directory to keep one in.
   */
  static required(env: NodeJS.ProcessEnv): DefaultProject {
    const found = DefaultProject.of(env);
    if (found === undefined) {
      throw new ZitadelError(
        "E_VALIDATION",
        "There is no config directory to keep the project in",
        {
          hint: "Set XDG_CONFIG_HOME to a directory you own, then choose the project again.",
        },
      );
    }
    return found;
  }

  /**
   * Where the choice is kept.
   *
   * @returns The file's path.
   */
  get location(): string {
    return this.path;
  }

  /**
   * The project chosen, if one was.
   *
   * @returns The choice, or undefined.
   */
  async read(): Promise<ChosenProject | undefined> {
    const text = await readFile(this.path, "utf8").catch(() => {
      // Missing or unreadable, the file chooses nothing: a command that never
      // needed the choice must not stop for it.
      return undefined;
    });
    if (text === undefined) {
      return undefined;
    }
    try {
      const parsed = JSON.parse(text) as Partial<DefaultProjectFile> | null;
      const project = parsed?.version === 1 ? parsed.project : undefined;
      if (
        typeof project?.server === "string" &&
        typeof project.project_id === "string" &&
        project.project_id.trim() !== "" &&
        isWebOrigin(project.server)
      ) {
        return project;
      }
    } catch (error) {
      if (!(error instanceof SyntaxError)) {
        throw error;
      }
    }
    return undefined;
  }

  /**
   * Chooses `projectId` on `server`, in place of any earlier choice. Written
   * beside the file and renamed into place, so a concurrent reader sees the old
   * choice or the new one.
   *
   * @param server - The server's URL.
   * @param projectId - The project's id.
   * @returns What was kept.
   */
  async choose(server: string, projectId: string): Promise<ChosenProject> {
    const project: ChosenProject = {
      server: new URL(server).origin,
      project_id: projectId,
      chosen_at: new Date().toISOString(),
    };
    const dir = dirname(this.path);
    await mkdir(dir, { recursive: true, mode: 0o700 });
    const staging = `${this.path}.${randomBytes(6).toString("hex")}.tmp`;
    const file: DefaultProjectFile = { version: 1, project };
    try {
      await writeFile(staging, `${JSON.stringify(file, null, 2)}\n`, { mode: 0o600 });
      await chmod(staging, 0o600);
      await rename(staging, this.path);
    } catch (error) {
      await rm(staging, { force: true });
      throw error;
    }
    return project;
  }

  /**
   * Forgets the choice.
   *
   * @returns What was chosen, if anything was.
   */
  async forget(): Promise<ChosenProject | undefined> {
    const chosen = await this.read();
    await rm(this.path, { force: true });
    return chosen;
  }
}

/**
 * Whether a kept server is an http or https origin, as `choose` writes one; a
 * hand-edited one that is not chooses nothing.
 *
 * @param server - The kept value.
 * @returns Whether it is one.
 */
function isWebOrigin(server: string): boolean {
  try {
    const url = new URL(server);
    return (url.protocol === "https:" || url.protocol === "http:") && url.origin === server;
  } catch {
    return false;
  }
}
