import { readdir, readFile } from "node:fs/promises";
import { dirname, isAbsolute, join, relative, resolve, sep } from "node:path";

import type { Places } from "./explain";
import type { ChosenLogin } from "./logins";
import { signUpWithoutPassword, type CredentialMethods, type FlowShape } from "./profiles";

/**
 * A file of a configuration cannot be read as what it has to be: JSON that
 * does not parse, or a `checks.json` that holds something a promise cannot
 * say.
 *
 * The run throws it before it creates a project or walks anything, since no
 * check means anything about a configuration that cannot be read. Whoever runs
 * the checks tells the developer, who fixes the file.
 */
export class ConfigurationError extends Error {
  /** The file, from the folder that holds `.zitadel/`. */
  readonly file: string;
  /** What is wrong with it. */
  readonly problem: string;
  /**
   * Which configuration the file belongs to: the one being checked, or the
   * one from before the change it is compared with.
   */
  readonly side: "change" | "baseline";

  constructor(file: string, problem: string, side: "change" | "baseline" = "change") {
    super(`${file}: ${problem}`);
    this.name = "ConfigurationError";
    this.file = file;
    this.problem = problem;
    this.side = side;
  }
}

/** What the checks are told beside the configuration, from the folder that holds `.zitadel/`. */
export const CHECKS_FILE = ".zitadel/checks.json";

export interface SchemaProperty {
  type?: string;
  format?: string;
  enum?: unknown[];
  const?: unknown;
  minLength?: number;
  maxLength?: number;
}

export interface ConnectionInfo {
  slug: string;
  /** Where the connection is defined, from the folder that holds `.zitadel/`. */
  file: string;
  template?: string;
  /** What a login's button calls it. */
  displayName?: string;
  claimMapping: Record<string, string>;
  verifiedClaims: Record<string, string | true>;
  /** The scopes the connection asks for; unset means the server's default. */
  scopes?: string[];
}

export interface ConfigFacts {
  properties: Map<string, SchemaProperty>;
  required: Set<string>;
  connections: ConnectionInfo[];
  mfa: boolean;
  /** The credentials a user can come to hold under this configuration. */
  methods: CredentialMethods;
  /** The `objectType` of the schema people sign in with. */
  userType?: string;
  /** The property people identify themselves with. */
  identifier?: string;
  /** The shortest password the policy allows, when it sets one. */
  passwordMinLength?: number;
  /** Where its steps, connections and schema are defined, for a fix to name. */
  places: Places;
}

interface RawSchema {
  $id?: string;
  properties?: Record<string, SchemaProperty>;
  required?: string[];
  objectType?: string;
  "x-identifier"?: string;
  "x-auth-methods"?: Record<string, { enabled?: boolean } | undefined>;
}

/**
 * Read what the configuration before the change holds, so a file that cannot
 * be read there says which of the two configurations it belongs to.
 */
export async function fromBaseline<T>(reading: Promise<T>): Promise<T> {
  try {
    return await reading;
  } catch (error) {
    if (error instanceof ConfigurationError) {
      throw new ConfigurationError(error.file, error.problem, "baseline");
    }
    throw error;
  }
}

/**
 * A JSON file of a configuration, parsed.
 *
 * @param configDir - The folder that holds `.zitadel/`.
 * @param file - The file, from that folder.
 */
export async function readJson<T>(configDir: string, file: string): Promise<T> {
  const raw = await readFile(join(configDir, file), "utf8");
  try {
    return JSON.parse(raw) as T;
  } catch (error) {
    throw new ConfigurationError(file, notJson(error));
  }
}

/** What is wrong with text that does not parse as JSON, in the parser's words. */
export function notJson(error: unknown): string {
  return `not valid JSON (${error instanceof Error ? error.message : String(error)})`;
}

/** The OIDC connections a configuration declares, as the checks need them. */
async function readConnections(configDir: string): Promise<ConnectionInfo[]> {
  const dir = join(configDir, ".zitadel", "connections");
  const files = await readdir(dir).catch(() => [] as string[]);
  const connections: ConnectionInfo[] = [];
  for (const name of files.filter((entry) => entry.endsWith(".json")).sort()) {
    const file = `.zitadel/connections/${name}`;
    const parsed = await readJson<{
      slug: string;
      protocol?: string;
      template?: string;
      display_name?: string;
      claim_mapping?: Record<string, string>;
      verified_claims?: Record<string, string | true>;
      oidc?: { scopes?: string[] };
    }>(configDir, file);
    if (parsed.protocol === "oidc") {
      connections.push({
        slug: parsed.slug,
        file,
        template: parsed.template,
        displayName: parsed.display_name,
        claimMapping: parsed.claim_mapping ?? {},
        verifiedClaims: parsed.verified_claims ?? {},
        scopes: parsed.oidc?.scopes,
      });
    }
  }
  return connections;
}

/**
 * Read the facts the checks derive from `.zitadel/`. Kept in one module so the
 * on-disk layout of schemas, login flows, policies and connections is read in
 * one place.
 *
 * @param configDir - The folder that holds `.zitadel/`.
 * @param login - The login that is walked. What the stored flow lets people do
 *   says nothing about any other.
 */
export async function readConfigFacts(
  configDir: string,
  { kind, app }: ChosenLogin = { kind: "flow" },
): Promise<ConfigFacts> {
  const flowFiles = await readJsonFiles<FlowShape & { user_schema?: string }>(configDir, "flows");
  const flows = flowFiles.map(({ content }) => content);
  const schemaFiles = await readJsonFiles<RawSchema>(configDir, "schemas");
  const chosen = chooseLoginSchema(schemaFiles, flows);

  const properties = new Map<string, SchemaProperty>();
  const required = new Set<string>();
  const enabled = { password: false, passkey: false };
  let userType: string | undefined;
  let identifier: string | undefined;
  let schemaFile: string | undefined;

  if (chosen) {
    const { file, content: schema } = chosen;
    schemaFile = file;
    for (const [name, definition] of Object.entries(schema.properties ?? {})) {
      properties.set(name, definition);
    }
    for (const name of schema.required ?? []) {
      required.add(name);
    }
    const methods = schema["x-auth-methods"];
    if (methods) {
      userType = schema.objectType;
      identifier = schema["x-identifier"];
      enabled.password = methods.password?.enabled === true;
      enabled.passkey = methods.passkey?.enabled === true;
    }
  }

  // A passkey is something a user can come to hold only where a step lets
  // them create one; the default schema enables passkeys for every project.
  // Without a stored flow nothing says beforehand, so the schema decides alone.
  const createsPasskeys =
    kind !== "flow" ||
    flows.some((flow) =>
      (flow.steps ?? []).some((step) =>
        (step.actions ?? []).some((action) => action.kind === "passkey_register"),
      ),
    );
  const stepFiles = new Map<string, string>();
  for (const { file, content } of flowFiles) {
    for (const step of content.steps ?? []) {
      if (step.name !== undefined && !stepFiles.has(step.name)) {
        stepFiles.set(step.name, file);
      }
    }
  }
  const connections = await readConnections(configDir);
  const policy = async <T>(name: string): Promise<T | undefined> => {
    const file = `.zitadel/policies/${name}.json`;
    let raw: string;
    try {
      raw = await readFile(join(configDir, file), "utf8");
    } catch {
      return undefined;
    }
    try {
      return (JSON.parse(raw) as { config?: T }).config;
    } catch (error) {
      throw new ConfigurationError(file, notJson(error));
    }
  };
  const authentication = await policy<{ mfa_enforced?: boolean }>("authentication");
  const password = await policy<{ min_length?: number }>("password");
  return {
    properties,
    required,
    connections,
    mfa: authentication?.mfa_enforced === true,
    methods: {
      password: enabled.password,
      passkey: enabled.passkey && createsPasskeys,
      // The calls sign up whoever brings a passkey and no password. Whether an
      // app's pages do is not known.
      passkeyAlone:
        !enabled.password ||
        kind === "calls" ||
        (kind === "flow" && flows.some(signUpWithoutPassword)),
    },
    userType,
    identifier,
    passwordMinLength: password?.min_length,
    places: {
      flows: stepFiles,
      connections: new Map(connections.map(({ slug, file }) => [slug, file])),
      ...(schemaFile ? { schema: schemaFile } : {}),
      ...(app ? { app } : {}),
      ...(kind === "calls" ? { calls: true } : {}),
    },
  };
}

/** Whether a configuration stores a flow, which the login Zitadel serves needs. */
export async function hasFlows(configDir: string): Promise<boolean> {
  const files = await readdir(join(configDir, ".zitadel", "flows")).catch(() => [] as string[]);
  return files.some((name) => name.endsWith(".json"));
}

/**
 * Project-relative paths outside `.zitadel/` referenced via `{ "$file": "…" }`
 * inside `.zitadel/` (such as a branding Liquid template kept elsewhere in the
 * project). Paths that stay inside `.zitadel/` or escape `configDir` are
 * omitted.
 */
export async function externalReferencedFiles(configDir: string): Promise<string[]> {
  const brandingFiles = await readJsonFiles<unknown>(configDir, "branding");
  const root = resolve(configDir);
  const found = new Set<string>();
  for (const { file, content } of brandingFiles) {
    const base = dirname(join(root, file));
    for (const ref of collectFileRefs(content)) {
      const target = resolve(base, ref);
      const rel = relative(root, target);
      if (
        rel === "" ||
        rel.startsWith("..") ||
        isAbsolute(rel) ||
        rel.split(sep)[0] === ".zitadel"
      ) {
        continue;
      }
      found.add(rel.split(sep).join("/"));
    }
  }
  return [...found].sort();
}

/**
 * Pick the schema the login flows sign people in with, rather than merging
 * unrelated schemas in `.zitadel/schemas/` together.
 */
function chooseLoginSchema(
  schemas: readonly { file: string; content: RawSchema }[],
  flows: readonly (FlowShape & { user_schema?: string })[],
): { file: string; content: RawSchema } | undefined {
  const serving = flows.filter(
    (flow) => flow.purposes?.login !== undefined || flow.purposes?.register !== undefined,
  );
  const handles = new Set(
    (serving.length > 0 ? serving : flows)
      .map((flow) => flow.user_schema)
      .filter((handle): handle is string => typeof handle === "string" && handle !== ""),
  );
  const matchesHandle = ({ content }: { content: RawSchema }): boolean =>
    (content.objectType !== undefined && handles.has(content.objectType)) ||
    (content.$id !== undefined && handles.has(content.$id));

  return (
    schemas.find(
      (entry) => matchesHandle(entry) && entry.content["x-auth-methods"] !== undefined,
    ) ??
    schemas.find(matchesHandle) ??
    schemas.find((entry) => entry.content["x-auth-methods"] !== undefined) ??
    schemas[0]
  );
}

function collectFileRefs(value: unknown): string[] {
  if (typeof value !== "object" || value === null) {
    return [];
  }
  if (Array.isArray(value)) {
    return value.flatMap(collectFileRefs);
  }
  const record = value as Record<string, unknown>;
  const keys = Object.keys(record);
  if (keys.length === 1 && keys[0] === "$file" && typeof record.$file === "string") {
    return [record.$file];
  }
  return Object.values(record).flatMap(collectFileRefs);
}

/**
 * Every `.json` file of a folder under `.zitadel/`, parsed, with its path
 * from the folder that holds `.zitadel/`; none when the folder is missing.
 */
async function readJsonFiles<T>(
  configDir: string,
  folder: string,
): Promise<{ file: string; content: T }[]> {
  const dir = join(configDir, ".zitadel", folder);
  const files = (await readdir(dir).catch(() => [] as string[]))
    .filter((name) => name.endsWith(".json"))
    .sort();
  return Promise.all(
    files.map(async (name) => {
      const file = `.zitadel/${folder}/${name}`;
      return { file, content: await readJson<T>(configDir, file) };
    }),
  );
}
