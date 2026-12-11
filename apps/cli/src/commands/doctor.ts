import { execFile } from "node:child_process";
import { stat } from "node:fs/promises";
import path from "node:path";

import { compare, inSync } from "../lib/compare.ts";
import { resolveTarget, type Target, type Workspace } from "../lib/environments.ts";
import { CliError } from "../lib/errors.ts";
import { readFiles } from "../lib/files.ts";
import { type LoginConfigApi, readLive } from "../lib/live.ts";
import { type Resource, variablesIn } from "../lib/resources.ts";
import { validate } from "./validate.ts";

/** One thing `doctor` looked at. */
type Check = Readonly<{
  /** Stable, for a caller that reads `--json`. */
  id: "map" | "files" | "secrets_ignored" | "credential" | "connection" | "variables" | "in_sync";
  /** The environment the check is about, or `null` for the repository. */
  environment: string | null;
  status: "ok" | "warn" | "fail";
  message: string;
  /** What to do about it. */
  hint?: string;
  details?: readonly string[];
}>;

export type DoctorResult = Readonly<{
  /** Whether no check failed. A warning does not make it unhealthy. */
  healthy: boolean;
  checks: readonly Check[];
}>;

export type DoctorOptions = Readonly<{
  workspace: Workspace;
  variables: Readonly<Record<string, string | undefined>>;
  /** Only this environment, or every one the map file names. */
  environment: string | undefined;
  connect: (target: Target) => LoginConfigApi;
  /** An error as a message and what to do about it. */
  explain: (error: unknown) => { message: string; hint?: string; details: readonly string[] };
}>;

/** Whether git ignores `file`; `undefined` when git cannot say. */
function ignoredByGit(root: string, file: string): Promise<boolean | undefined> {
  return new Promise((resolve) => {
    execFile("git", ["check-ignore", "-q", file], { cwd: root }, (error) => {
      if (!error) resolve(true);
      // 1 says "not ignored"; anything else is no git or no repository.
      else resolve((error as { code?: unknown }).code === 1 ? false : undefined);
    });
  });
}

async function checkFiles(configDir: string): Promise<{ check: Check; resources: Resource[] }> {
  const base = { id: "files", environment: null } as const;
  try {
    const result = await validate(configDir);
    const { resources } = await readFiles(configDir);
    const count = `${result.resources} config file${result.resources === 1 ? "" : "s"}`;
    return {
      resources: [...resources],
      check:
        result.warnings.length > 0
          ? {
              ...base,
              status: "warn",
              message: `${count} can be applied, with warnings.`,
              details: result.warnings,
            }
          : {
              ...base,
              status: "ok",
              message: `${count} can be applied as far as a check without a server can tell.`,
            },
    };
  } catch (error) {
    if (!(error instanceof CliError)) throw error;
    if (error.code === "no_files") {
      return {
        resources: [],
        check: {
          ...base,
          status: "warn",
          message: `There are no config files under ${configDir}: the project is changed directly.`,
          hint: "Run `zitadel pull` to keep the login config as files.",
        },
      };
    }
    return {
      resources: [],
      check: { ...base, status: "fail", message: error.message, details: error.details },
    };
  }
}

async function checkSecretsIgnored(root: string): Promise<Check | undefined> {
  const base = { id: "secrets_ignored", environment: null } as const;
  const unignored: string[] = [];
  for (const name of [".env.local", ".env"]) {
    const there = await stat(path.join(root, name)).then(
      () => true,
      () => false,
    );
    if (there && (await ignoredByGit(root, name)) === false) unignored.push(name);
  }
  if (unignored.length === 0) return undefined;
  return {
    ...base,
    status: "warn",
    message: `git does not ignore ${unignored.join(" and ")}.`,
    hint: "Keep project secrets out of a file that is committed: add it to .gitignore.",
  };
}

async function checkEnvironment(
  options: DoctorOptions,
  environment: string | undefined,
  files: readonly Resource[],
): Promise<Check[]> {
  const name = environment ?? null;
  const checks: Check[] = [];

  let target: Target;
  try {
    target = resolveTarget(options.workspace, environment, options.variables);
  } catch (error) {
    const { message, hint } = options.explain(error);
    return [
      { id: "credential", environment: name, status: "fail", message, ...(hint ? { hint } : {}) },
    ];
  }
  checks.push({
    id: "credential",
    environment: name,
    status: "ok",
    message: `A project secret is set for ${target.projectId}.`,
  });

  const api = options.connect(target);
  let live: Awaited<ReturnType<typeof readLive>>;
  try {
    live = await readLive(api);
  } catch (error) {
    const { message, hint, details } = options.explain(error);
    checks.push({
      id: "connection",
      environment: name,
      status: "fail",
      message: `${target.url} did not answer for ${target.projectId}: ${message}`,
      ...(hint ? { hint } : {}),
      ...(details.length > 0 ? { details } : {}),
    });
    return checks;
  }
  checks.push({
    id: "connection",
    environment: name,
    status: "ok",
    message: `${target.url} answers; version ${live.version} is live with ${live.resources.length + live.unreadable.length} resources.`,
  });
  if (files.length === 0) return checks;

  const referenced = variablesIn(files);
  if (referenced.length > 0) {
    try {
      const held = await api.listVariables();
      const missing = referenced.filter((variable) => held[variable]?.primary === undefined);
      checks.push(
        missing.length === 0
          ? {
              id: "variables",
              environment: name,
              status: "ok",
              message: `Every variable the files reference has a value (${referenced.length}).`,
            }
          : {
              id: "variables",
              environment: name,
              status: "fail",
              message: `${missing.length} variable${missing.length === 1 ? "" : "s"} the files reference ${missing.length === 1 ? "has" : "have"} no value on this project; an apply would be refused.`,
              hint: "Give each a value on this project (setVariables).",
              details: missing,
            },
      );
    } catch (error) {
      checks.push({
        id: "variables",
        environment: name,
        status: "warn",
        message: `The project's variables could not be read: ${options.explain(error).message}`,
        details: referenced,
      });
    }
  }

  const differences = compare(files, live.resources, live.unreadable).filter(
    ({ change }) => change !== "same" && change !== "unknown",
  );
  checks.push(
    inSync(differences)
      ? {
          id: "in_sync",
          environment: name,
          status: "ok",
          message: "The files and the project hold the same login config.",
        }
      : {
          id: "in_sync",
          environment: name,
          status: "warn",
          message: `The files and the project differ in ${differences.length} resource${differences.length === 1 ? "" : "s"}.`,
          hint: `Run \`zitadel diff${environment ? ` --env ${environment}` : ""}\` to see what an apply would change.`,
        },
  );
  return checks;
}

/**
 * Looks at everything a command depends on and says what is wrong, all at
 * once: the map file, the config files, and for each environment its secret,
 * its server, the variables the files reference and whether it holds what the
 * files hold. Reads only; changes nothing, here or on a project.
 */
export async function doctor(options: DoctorOptions): Promise<DoctorResult> {
  const { workspace } = options;
  const names = Object.keys(workspace.environments);
  const checks: Check[] = [];

  checks.push(
    workspace.mapped && names.length > 0
      ? {
          id: "map",
          environment: null,
          status: "ok",
          message: `zitadel.json names ${names.length} environment${names.length === 1 ? "" : "s"}: ${names.join(", ")}.`,
        }
      : {
          id: "map",
          environment: null,
          status: "warn",
          message: workspace.mapped
            ? "zitadel.json names no environment; the project comes from ZITADEL_PROJECT_ID and ZITADEL_URL."
            : `There is no zitadel.json in ${workspace.root}; the project comes from ZITADEL_PROJECT_ID and ZITADEL_URL.`,
          hint: 'Name each environment\'s project in zitadel.json: {"environments": {"<name>": {"project_id": "…", "url": "…"}}}.',
        },
  );

  const files = await checkFiles(workspace.configDir);
  checks.push(files.check);
  const ignored = await checkSecretsIgnored(workspace.root);
  if (ignored) checks.push(ignored);

  const environments: (string | undefined)[] =
    options.environment !== undefined
      ? [options.environment]
      : names.length > 0
        ? names
        : [undefined];
  for (const environment of environments) {
    checks.push(...(await checkEnvironment(options, environment, files.resources)));
  }

  return { healthy: checks.every(({ status }) => status !== "fail"), checks };
}
