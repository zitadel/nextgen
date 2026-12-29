import { readdir, readFile } from "node:fs/promises";
import { dirname, isAbsolute, join, relative, resolve, sep } from "node:path";

import type { Places } from "./explain";
import type { ChosenLogin } from "./logins";
import type { Credential } from "./login";
import { signUpAsks, type CredentialMethods, type FlowShape } from "./profiles";
import type { LengthBounds } from "./values";
import { OWN_WAYS } from "./ways";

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
  /** One type, or a list where the value may also be `null`. */
  type?: string | string[];
  format?: string;
  enum?: unknown[];
  const?: unknown;
  minLength?: number;
  maxLength?: number;
  minimum?: number;
  maximum?: number;
  exclusiveMinimum?: number;
  exclusiveMaximum?: number;
  multipleOf?: number;
  /** What an object holds. */
  properties?: Record<string, SchemaProperty>;
  required?: string[];
  /** What a list holds. */
  items?: SchemaProperty;
  minItems?: number;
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
  /** What a user can have, by path: `email`, and `account.email` for one inside an object. */
  properties: Map<string, SchemaProperty>;
  /** The paths a user has to have a value at. */
  required: Set<string>;
  connections: ConnectionInfo[];
  mfa: boolean;
  /** The credentials a user can come to hold under this configuration. */
  methods: CredentialMethods;
  /** What new people sign up with where they do not come through a connection. */
  signsUpWith: Credential;
  /**
   * Everything of their own new people might sign up with. Nothing says
   * beforehand what an app's pages offer, so for those it is whatever the
   * schema enables.
   */
  maySignUpWith: Credential[];
  /** The `objectType` of the schema people sign in with. */
  userType?: string;
  /** The property people identify themselves with. */
  identifier?: string;
  /** How long the policy lets a new password be, as far as it says. */
  passwordLength: LengthBounds;
  /** Where its steps, connections and schema are defined, for a fix to name. */
  places: Places;
  /**
   * The same configuration for the people of each other schema that says how
   * they sign in, also where it turns every way off: a promise can be about
   * them. A stored flow signs in people of one schema, so for a flow there are
   * none.
   */
  others: ConfigFacts[];
  /** The `objectType` of every schema there is. */
  schemas: ReadonlySet<string>;
}

/**
 * What `facts` says to the people who have their account under the schema
 * that `theirs` is about. Where that schema is gone, their account is still
 * as it said.
 */
export function factsFor(facts: ConfigFacts, theirs: ConfigFacts): ConfigFacts {
  const { userType, properties, required, identifier, methods, signsUpWith, maySignUpWith } =
    theirs;
  return (
    [facts, ...facts.others].find((candidate) => candidate.userType === userType) ?? {
      ...facts,
      userType,
      properties,
      required,
      identifier,
      methods,
      signsUpWith,
      maySignUpWith,
      places: { ...facts.places, schema: theirs.places.schema },
    }
  );
}

interface RawSchema extends Pick<SchemaProperty, "properties" | "required"> {
  $id?: string;
  objectType?: string;
  "x-identifier"?: string;
  "x-auth-methods"?: Record<string, { enabled?: boolean } | undefined>;
}

/**
 * What a schema says a user can have and has to have, by path, as the server
 * reads it: a required object stands for what it requires itself, or for
 * itself where it leaves open which of its properties there are.
 */
function pathsOf(
  { properties = {}, required = [] }: Pick<SchemaProperty, "properties" | "required">,
  parent = "",
): Pick<ConfigFacts, "properties" | "required"> {
  const found = { properties: new Map<string, SchemaProperty>(), required: new Set<string>() };
  for (const name of required) {
    if (!properties[name]?.required?.length) {
      found.required.add(parent + name);
    }
  }
  for (const [name, definition] of Object.entries(properties)) {
    const path = parent + name;
    const inside = pathsOf(definition, `${path}.`);
    if (inside.properties.size === 0 || found.required.has(path)) {
      found.properties.set(path, definition);
    }
    for (const [each, theirs] of inside.properties) {
      found.properties.set(each, theirs);
    }
    if (required.includes(name)) {
      for (const each of inside.required) {
        found.required.add(each);
      }
    }
  }
  return found;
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
 * Read something a configuration may do without: nothing when it is not
 * there. Anything else that keeps it from being read is a mistake to fix,
 * since a run without it would say less than its author meant, and pass.
 *
 * @param path - The file or the folder, from the folder that holds `.zitadel/`.
 */
async function unlessAbsent<T>(path: string, reading: Promise<T>): Promise<T | undefined> {
  try {
    return await reading;
  } catch (error) {
    const { code, message } = error as NodeJS.ErrnoException;
    if (code === "ENOENT") {
      return undefined;
    }
    throw new ConfigurationError(path, `cannot be read (${message ?? String(error)})`);
  }
}

/**
 * The text of a file a configuration may do without, or nothing.
 *
 * @param configDir - The folder that holds `.zitadel/`.
 * @param file - The file, from that folder.
 */
export const readText = (configDir: string, file: string): Promise<string | undefined> =>
  unlessAbsent(file, readFile(join(configDir, file), "utf8"));

/** The `.json` files of a folder under `.zitadel/`, in order, by their path from the folder that holds it. */
async function jsonFiles(configDir: string, folder: string): Promise<string[]> {
  const path = `.zitadel/${folder}`;
  const names = (await unlessAbsent(path, readdir(join(configDir, path)))) ?? [];
  return names
    .filter((name) => name.endsWith(".json"))
    .sort()
    .map((name) => `${path}/${name}`);
}

/**
 * A JSON file of a configuration, parsed.
 *
 * @param configDir - The folder that holds `.zitadel/`.
 * @param file - The file, from that folder.
 */
export async function readJson<T>(configDir: string, file: string): Promise<T> {
  const raw = await readText(configDir, file);
  if (raw === undefined) {
    throw new ConfigurationError(file, "is not there");
  }
  return parsed(file, raw);
}

function parsed<T>(file: string, raw: string): T {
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
  const connections: ConnectionInfo[] = [];
  for (const file of await jsonFiles(configDir, "connections")) {
    const connection = await readJson<{
      slug: string;
      protocol?: string;
      template?: string;
      display_name?: string;
      claim_mapping?: Record<string, string>;
      verified_claims?: Record<string, string | true>;
      oidc?: { scopes?: string[] };
    }>(configDir, file);
    if (connection.protocol === "oidc") {
      connections.push({
        slug: connection.slug,
        file,
        template: connection.template,
        displayName: connection.display_name,
        claimMapping: connection.claim_mapping ?? {},
        verifiedClaims: connection.verified_claims ?? {},
        scopes: connection.oidc?.scopes,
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
 * @param before - What the configuration before the change says. New people
 *   go on signing up under the schema they did, as long as it is there.
 */
export async function readConfigFacts(
  configDir: string,
  { kind, app }: ChosenLogin = { kind: "flow" },
  before?: ConfigFacts,
): Promise<ConfigFacts> {
  const flowFiles = await readJsonFiles<FlowShape & { user_schema?: string }>(configDir, "flows");
  const flows = flowFiles.map(({ content }) => content);
  const schemaFiles = await readJsonFiles<RawSchema>(configDir, "schemas");
  const chosen = chooseLoginSchema(schemaFiles, flows, before?.userType);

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
    const raw = await readText(configDir, file);
    return raw === undefined ? undefined : parsed<{ config?: T }>(file, raw).config;
  };
  const authentication = await policy<{ mfa_enforced?: boolean }>("authentication");
  const password = await policy<{ min_length?: number; max_length?: number }>("password");
  const schemas = new Set(
    schemaFiles.flatMap(({ content }) => (content.objectType ? [content.objectType] : [])),
  );
  const asked = kind === "flow" ? flows.map(signUpAsks) : [];
  /** The configuration for the people of one schema. */
  const under = (schema?: SchemaFile, others: ConfigFacts[] = []): ConfigFacts => {
    const content = schema?.content ?? {};
    const methods = content["x-auth-methods"];
    const enabled = methods?.password?.enabled === true;
    const passkey = methods?.passkey?.enabled === true && createsPasskeys;
    // The calls sign up whoever brings a passkey and no password.
    const passkeyAlone = !enabled || kind === "calls" || asked.some(({ alone }) => alone);
    // Where people choose a password they are taken to do so: what a passkey
    // alone gets them is what its profile shows.
    const choosePassword =
      enabled && (asked.some(({ password }) => password) || !asked.some(({ alone }) => alone));
    return {
      ...pathsOf(content),
      connections,
      mfa: authentication?.mfa_enforced === true,
      methods: { password: enabled, passkey, passkeyAlone },
      signsUpWith: passkey && !choosePassword ? "passkey" : "password",
      maySignUpWith: [
        ...(enabled ? (["password"] as const) : []),
        ...(passkey && (passkeyAlone || kind === "app") ? (["passkey"] as const) : []),
      ],
      userType: methods && content.objectType,
      identifier: methods && content["x-identifier"],
      passwordLength: { min: password?.min_length, max: password?.max_length },
      places: {
        flows: stepFiles,
        connections: new Map(connections.map(({ slug, file }) => [slug, file])),
        ...(schema ? { schema: schema.file } : {}),
        ...(app ? { app } : {}),
        ...(kind === "calls" ? { calls: true } : {}),
      },
      others,
      schemas,
    };
  };
  const others = schemaFiles
    .filter((schema) => kind !== "flow" && schema !== chosen)
    .map((schema) => under(schema))
    .filter(({ userType }) => userType);
  return under(chosen, others);
}

/** Whether a configuration stores a flow, which the login Zitadel serves needs. */
export async function hasFlows(configDir: string): Promise<boolean> {
  return (await jsonFiles(configDir, "flows")).length > 0;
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

interface SchemaFile {
  file: string;
  content: RawSchema;
}

/**
 * Pick the schema the login flows sign people in with, rather than merging
 * unrelated schemas in `.zitadel/schemas/` together. Where no flow names one,
 * it is the one of `earlier`, the `objectType` from before the change, and
 * else the first that lets people sign in with something of their own.
 */
function chooseLoginSchema(
  schemas: readonly SchemaFile[],
  flows: readonly (FlowShape & { user_schema?: string })[],
  earlier: string | undefined,
): SchemaFile | undefined {
  const serving = flows.filter(
    (flow) => flow.purposes?.login !== undefined || flow.purposes?.register !== undefined,
  );
  const handles = new Set(
    (serving.length > 0 ? serving : flows)
      .map((flow) => flow.user_schema)
      .filter((handle): handle is string => typeof handle === "string" && handle !== ""),
  );
  const matchesHandle = ({ content }: SchemaFile): boolean =>
    (content.objectType !== undefined && handles.has(content.objectType)) ||
    (content.$id !== undefined && handles.has(content.$id));

  const methodsOf = ({ content }: SchemaFile) => content["x-auth-methods"];
  const names = (entry: SchemaFile): boolean => methodsOf(entry) !== undefined;
  // A schema can name its methods and switch every one off.
  const enables = (entry: SchemaFile): boolean =>
    OWN_WAYS.some((way) => methodsOf(entry)?.[way]?.enabled === true);
  return (
    schemas.find((entry) => matchesHandle(entry) && names(entry)) ??
    schemas.find(matchesHandle) ??
    schemas.find((entry) => earlier && entry.content.objectType === earlier && names(entry)) ??
    schemas.find(enables) ??
    schemas.find(names) ??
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
  const files = await jsonFiles(configDir, folder);
  return Promise.all(
    files.map(async (file) => ({ file, content: await readJson<T>(configDir, file) })),
  );
}
