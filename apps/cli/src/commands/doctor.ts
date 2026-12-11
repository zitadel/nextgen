import { execFile } from "node:child_process";
import { stat } from "node:fs/promises";
import path from "node:path";

import { compare, inSync } from "../lib/compare.ts";
import { resolveTarget, type Target, type Workspace } from "../lib/environments.ts";
import { CliError } from "../lib/errors.ts";
import { readFiles } from "../lib/files.ts";
import { type LoginConfigApi, type ProjectInfo, readLive } from "../lib/live.ts";
import { type Resource, variablesIn } from "../lib/resources.ts";
import { validate } from "./validate.ts";

/** One thing `doctor` looked at. */
type Check = Readonly<{
  /** Stable, for a caller that reads `--json`. */
  id:
    | "map"
    | "files"
    | "secrets_ignored"
    | "credential"
    | "server"
    | "project"
    | "connection"
    | "variables"
    | "in_sync";
  /** The environment the check is about, or `null` for the repository. */
  environment: string | null;
  status: "ok" | "warn" | "fail";
  message: string;
  /** What to do about it. */
  hint?: string;
  details?: readonly string[];
}>;

/** Where one environment points, as far as `doctor` could find out. */
type EnvironmentSummary = Readonly<{
  /** `null` without a map file. */
  name: string | null;
  url?: string;
  project_id?: string;
  project_name?: string;
  /** Whether the server runs on this machine. */
  local?: boolean;
  claim?: ProjectInfo["claim"]["status"];
  /** When an unclaimed project stops. */
  claim_window_ends_at?: string;
  /** Whether the project serves only loopback origins such as localhost. */
  development?: boolean;
}>;

export type DoctorResult = Readonly<{
  /** Whether no check failed. A warning does not make it unhealthy. */
  healthy: boolean;
  environments: readonly EnvironmentSummary[];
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
  /** The time a claim window is measured from; now, outside a test. */
  now?: Date;
}>;

/** An unclaimed project this close to stopping is a warning. */
const CLAIM_WARNING_DAYS = 3;
const DAY = 24 * 60 * 60 * 1000;

/** Whether a URL or an origin pattern names this machine. */
function isLoopback(url: string): boolean {
  const host = /^[a-z][a-z0-9+.-]*:\/\/(\[[^\]]*\]|[^/:]*)/i.exec(url)?.[1]?.toLowerCase();
  return (
    host === "localhost" ||
    host === "127.0.0.1" ||
    host === "[::1]" ||
    (host?.endsWith(".localhost") ?? false)
  );
}

function day(timestamp: string): string {
  return timestamp.slice(0, 10);
}

/** What the project's claim means for someone about to work on it. */
function checkProject(
  project: ProjectInfo,
  target: Target,
  environment: string | null,
  now: Date,
): Check {
  const base = { id: "project", environment } as const;
  const named = `"${project.name}" (${target.projectId})`;
  const development =
    project.origins.length > 0 && project.origins.every(({ pattern }) => isLoopback(pattern))
      ? " It serves only loopback origins: a development project."
      : "";
  const { status, window_ends_at: ends, deletes_at: deletes } = project.claim;
  if (status === "stopped") {
    return {
      ...base,
      status: "fail",
      message: `${named} is stopped: nobody claimed it${ends ? ` by ${day(ends)}` : ""}${deletes ? `, and it is deleted on ${day(deletes)}` : ""}.`,
    };
  }
  if (status === "claimed") {
    return { ...base, status: "ok", message: `${named} is claimed.${development}` };
  }
  if (!ends) {
    return { ...base, status: "ok", message: `${named} is not claimed.${development}` };
  }
  const left = Math.ceil((Date.parse(ends) - now.getTime()) / DAY);
  return left <= CLAIM_WARNING_DAYS
    ? {
        ...base,
        status: "warn",
        message: `${named} is not claimed and stops ${left <= 0 ? "today" : `in ${left} day${left === 1 ? "" : "s"}`}, on ${day(ends)}.${development}`,
        hint: "Hand a person the project's claim link (createProjectClaim) before then.",
      }
    : {
        ...base,
        status: "ok",
        message: `${named} is not claimed; it stops on ${day(ends)} unless a person claims it.${development}`,
      };
}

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
): Promise<{ summary: EnvironmentSummary; checks: Check[] }> {
  const name = environment ?? null;
  const checks: Check[] = [];
  const mapped =
    environment === undefined ? undefined : options.workspace.environments[environment];
  let summary: EnvironmentSummary = {
    name,
    ...(mapped?.url ? { url: mapped.url, local: isLoopback(mapped.url) } : {}),
    ...(mapped?.project_id ? { project_id: mapped.project_id } : {}),
  };

  let target: Target;
  try {
    target = resolveTarget(options.workspace, environment, options.variables);
  } catch (error) {
    const { message, hint } = options.explain(error);
    checks.push({
      id: "credential",
      environment: name,
      status: "fail",
      message,
      ...(hint ? { hint } : {}),
    });
    return { summary, checks };
  }
  summary = {
    ...summary,
    url: target.url,
    local: isLoopback(target.url),
    project_id: target.projectId,
  };
  checks.push({
    id: "credential",
    environment: name,
    status: "ok",
    message: `A project secret is set for ${target.projectId}.`,
  });

  const api = options.connect(target);
  try {
    await api.ready();
  } catch (error) {
    const { message, hint } = options.explain(error);
    checks.push({
      id: "server",
      environment: name,
      status: "fail",
      message: `${target.url} is not up: ${message}`,
      ...(hint ? { hint } : {}),
    });
    return { summary, checks };
  }
  checks.push({
    id: "server",
    environment: name,
    status: "ok",
    message: `${target.url} is up${summary.local ? ", on this machine" : ""}.`,
  });

  let project: ProjectInfo;
  try {
    project = await api.getProject();
  } catch (error) {
    const { message, hint } = options.explain(error);
    checks.push({
      id: "project",
      environment: name,
      status: "fail",
      message: `${target.projectId} could not be read with its secret: ${message}`,
      ...(hint ? { hint } : {}),
    });
    return { summary, checks };
  }
  const claim = checkProject(project, target, name, options.now ?? new Date());
  checks.push(claim);
  summary = {
    ...summary,
    project_name: project.name,
    claim: project.claim.status,
    ...(project.claim.status === "unclaimed" && project.claim.window_ends_at
      ? { claim_window_ends_at: project.claim.window_ends_at }
      : {}),
    development:
      project.origins.length > 0 && project.origins.every(({ pattern }) => isLoopback(pattern)),
  };
  // A stopped project answers nothing but the read above.
  if (claim.status === "fail") return { summary, checks };

  let live: Awaited<ReturnType<typeof readLive>>;
  try {
    live = await readLive(api);
  } catch (error) {
    const { message, hint, details } = options.explain(error);
    checks.push({
      id: "connection",
      environment: name,
      status: "fail",
      message: `The login config of ${target.projectId} could not be read: ${message}`,
      ...(hint ? { hint } : {}),
      ...(details.length > 0 ? { details } : {}),
    });
    return { summary, checks };
  }
  checks.push({
    id: "connection",
    environment: name,
    status: "ok",
    message: `Version ${live.version} is live with ${live.resources.length + live.unreadable.length} resources.`,
  });
  if (files.length === 0) return { summary, checks };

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
  return { summary, checks };
}

/**
 * Looks at everything a command depends on and says what is wrong, all at
 * once: the map file, the config files, and for each environment its secret,
 * whether its server is up, the project's claim, the variables the files
 * reference and whether it holds what the files hold. Reads only; changes nothing, here or on a project.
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
  const summaries: EnvironmentSummary[] = [];
  for (const environment of environments) {
    const result = await checkEnvironment(options, environment, files.resources);
    summaries.push(result.summary);
    checks.push(...result.checks);
  }

  return {
    healthy: checks.every(({ status }) => status !== "fail"),
    environments: summaries,
    checks,
  };
}
