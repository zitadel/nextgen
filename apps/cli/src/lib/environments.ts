import { readFile } from "node:fs/promises";
import path from "node:path";
import { parseEnv } from "node:util";

import { CliError } from "./errors.ts";

/** The checked-in file that names each environment's project (ADR 098 §5). */
const MAP_FILE = "zitadel.json";

/** Where the login config files live, relative to the map file. */
const DEFAULT_CONFIG_DIRECTORY = "zitadel";

type Environment = Readonly<{ project_id: string; url: string }>;

/** The repository as the CLI sees it. */
export type Workspace = Readonly<{
  /** The directory that holds the map file, or the working directory without one. */
  root: string;
  /** Absolute path of the login config files. */
  configDir: string;
  environments: Readonly<Record<string, Environment>>;
  /** Whether a map file was found. */
  mapped: boolean;
}>;

/** The project a command talks to, and the credential it uses. */
export type Target = Readonly<{
  /** The environment's name, or `undefined` when it came from variables alone. */
  environment: string | undefined;
  projectId: string;
  url: string;
  token: string;
}>;

async function findMapFile(from: string): Promise<string | undefined> {
  let directory = path.resolve(from);
  for (;;) {
    const candidate = path.join(directory, MAP_FILE);
    const found = await readFile(candidate).then(
      () => true,
      () => false,
    );
    if (found) return candidate;
    const parent = path.dirname(directory);
    if (parent === directory) return undefined;
    directory = parent;
  }
}

function invalidMap(file: string, why: string): CliError {
  return new CliError("invalid_map", `${file} ${why}.`, {
    hint: `It holds {"environments": {"<name>": {"project_id": "…", "url": "…"}}}.`,
  });
}

/** Finds the map file from `cwd` upwards and reads it. */
export async function findWorkspace(cwd: string): Promise<Workspace> {
  const file = await findMapFile(cwd);
  if (!file) {
    return {
      root: cwd,
      configDir: path.join(cwd, DEFAULT_CONFIG_DIRECTORY),
      environments: {},
      mapped: false,
    };
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(await readFile(file, "utf8"));
  } catch (error) {
    throw invalidMap(file, `is not valid JSON: ${(error as Error).message}`);
  }
  if (typeof parsed !== "object" || parsed === null || Array.isArray(parsed)) {
    throw invalidMap(file, "must hold a JSON object");
  }
  const { config, environments: listed } = parsed as { config?: unknown; environments?: unknown };
  if (config !== undefined && (typeof config !== "string" || config === "")) {
    throw invalidMap(file, "has a `config` that is not a directory name");
  }
  const environments: Record<string, Environment> = {};
  if (listed !== undefined) {
    if (typeof listed !== "object" || listed === null || Array.isArray(listed)) {
      throw invalidMap(file, "has `environments` that is not an object");
    }
    for (const [name, value] of Object.entries(listed)) {
      const entry = value as { project_id?: unknown; url?: unknown } | null;
      if (
        typeof entry !== "object" ||
        entry === null ||
        typeof entry.project_id !== "string" ||
        entry.project_id === "" ||
        typeof entry.url !== "string" ||
        entry.url === ""
      ) {
        throw invalidMap(file, `names the environment "${name}" without a project_id and a url`);
      }
      environments[name] = { project_id: entry.project_id, url: entry.url };
    }
  }
  const root = path.dirname(file);
  const configDir = path.resolve(root, config ?? DEFAULT_CONFIG_DIRECTORY);
  if (configDir !== root && !configDir.startsWith(root + path.sep)) {
    throw invalidMap(file, "has a `config` outside the directory that holds it");
  }
  return { root, configDir, environments, mapped: true };
}

/**
 * The variables a command reads: the process's, then what `.env.local` and
 * `.env` beside the map file add. A variable already set is never replaced,
 * so what a host or a pipeline sets wins over a file.
 */
export async function readVariables(
  root: string,
  processEnv: Readonly<Record<string, string | undefined>>,
): Promise<Record<string, string | undefined>> {
  const variables: Record<string, string | undefined> = { ...processEnv };
  for (const name of [".env.local", ".env"]) {
    const text = await readFile(path.join(root, name), "utf8").catch(() => undefined);
    if (text === undefined) continue;
    for (const [key, value] of Object.entries(parseEnv(text))) {
      if (variables[key] === undefined) variables[key] = value;
    }
  }
  return variables;
}

/** The variable that holds an environment's own project secret. */
export function secretVariableOf(environment: string): string {
  return `ZITADEL_PROJECT_SECRET_${environment.toUpperCase().replace(/[^A-Z0-9]/g, "_")}`;
}

/**
 * Which project a command talks to. With a map file, `--env` names one of its
 * environments, and may be left out when it holds exactly one. Without a map
 * file, the project comes from `ZITADEL_PROJECT_ID` and `ZITADEL_URL`, the
 * variables the app itself reads.
 */
export function resolveTarget(
  workspace: Workspace,
  requested: string | undefined,
  variables: Readonly<Record<string, string | undefined>>,
): Target {
  const names = Object.keys(workspace.environments);
  let environment = requested;
  if (environment === undefined && names.length === 1) environment = names[0];

  let projectId: string | undefined;
  let url: string | undefined;
  if (environment !== undefined) {
    const entry = workspace.environments[environment];
    if (!entry) {
      throw new CliError(
        "unknown_environment",
        names.length === 0
          ? `There is no environment "${environment}": no ${MAP_FILE} names any.`
          : `There is no environment "${environment}" in ${MAP_FILE}. It names: ${names.join(", ")}.`,
      );
    }
    projectId = entry.project_id;
    url = entry.url;
  } else if (names.length > 1) {
    throw new CliError("environment_required", `${MAP_FILE} names several environments.`, {
      hint: `Pass --env with one of: ${names.join(", ")}.`,
    });
  } else {
    projectId = variables.ZITADEL_PROJECT_ID;
    url = variables.ZITADEL_URL;
    if (!projectId || !url) {
      throw new CliError("no_project", "No project to talk to.", {
        hint: `Add a ${MAP_FILE} that names an environment, or set ZITADEL_PROJECT_ID and ZITADEL_URL.`,
      });
    }
  }

  const own = environment === undefined ? undefined : secretVariableOf(environment);
  const token = (own && variables[own]) || variables.ZITADEL_PROJECT_SECRET;
  if (!token) {
    throw new CliError("no_credential", "No project secret to sign the request with.", {
      hint: own
        ? `Set ${own} or ZITADEL_PROJECT_SECRET. Never write it into a committed file.`
        : "Set ZITADEL_PROJECT_SECRET. Never write it into a committed file.",
    });
  }
  return { environment, projectId, url, token };
}
