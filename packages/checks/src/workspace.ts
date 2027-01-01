import { randomBytes } from "node:crypto";
import { cp, mkdir, mkdtemp, readdir, readFile, rm, stat, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join, relative, sep } from "node:path";

import { createZitadelApi, ZitadelClient } from "@zitadel/api/client";

import { externalReferencedFiles } from "./configuration";
import { IdpDouble } from "./idp";
import type { CheckTarget, Holds, Person } from "./login";
import type { LengthBounds } from "./values";

/**
 * What a developer's `.zitadel/` holds besides the configuration, none of
 * which is copied into the throwaway project: the secret stays that
 * project's, `checks.json` is read by the checks only, and a local server's
 * data and the record of what the developer's own project last synced belong
 * to another project.
 */
const NOT_CONFIGURATION = new Set(["secret", "checks.json", "local", "state.json"]);

/** What an apply is asked to do: make a folder the throwaway project's configuration. */
export interface ApplyRequest {
  /**
   * The folder to apply. It holds the `.zitadel/` to apply, the project's
   * secret in it, and a `zitadel.json` that names the project and its server.
   */
  dir: string;
  /** The instance the project lives on. */
  baseUrl: string;
  projectId: string;
  projectSecret: string;
  /** What the apply is recorded as. */
  message: string;
}

/**
 * How a configuration reaches the server, so what the checks walk is what
 * applying the folder serves. Whoever runs the checks supplies it: the CLI
 * runs in process, the test kit runs the CLI. It answers with any warnings
 * and throws an {@link ApplyRefusal} when the configuration is refused. Any
 * other error is read as a refusal that says its message and suggests nothing.
 */
export type Apply = (request: ApplyRequest) => Promise<{ warnings: string[] }>;

/**
 * An apply that was refused: what it said, and what it suggests doing about
 * it when it suggests anything. The two stay apart so a check can say the one
 * as what happened and the other as the fix.
 */
export class ApplyRefusal extends Error {
  /** What the apply suggests doing about it. */
  readonly fix: string | undefined;

  /**
   * @param reason - What the apply said.
   * @param fix - What it suggests doing about it, when it suggests anything.
   */
  constructor(reason: string, fix?: string) {
    super(reason);
    this.name = "ApplyRefusal";
    this.fix = fix === undefined || fix.trim() === "" ? undefined : fix;
  }
}

/**
 * A throwaway project on the instance under test, holding a copy of the
 * configuration being checked. The addresses and credentials of each connection
 * in the copy are the IdP double's; nothing else is changed, so what is checked
 * is what the developer wrote.
 */
export class CheckProject {
  readonly target: CheckTarget;
  readonly dir: string;
  private readonly applyConfig: Apply;

  private constructor(target: CheckTarget, dir: string, applyConfig: Apply) {
    this.target = target;
    this.dir = dir;
    this.applyConfig = applyConfig;
  }

  static async create(
    baseUrl: string,
    origin: string,
    host: { apply: Apply; signal?: AbortSignal },
  ): Promise<CheckProject> {
    const { signal } = host;
    const api = createZitadelApi(new ZitadelClient({ baseUrl, signal }));
    const project = await api.createProject({
      name: `outcome-check-${Date.now()}`,
      origins: [{ pattern: origin, kind: "primary" }],
      seed_defaults: false,
    });
    const dir = await mkdtemp(join(tmpdir(), "zitadel-check-"));
    await mkdir(join(dir, ".zitadel"), { recursive: true });
    await writeFile(
      join(dir, "zitadel.json"),
      JSON.stringify({ project: project.id, server: baseUrl }, null, 2),
    );
    const secret = JSON.stringify({
      project_id: project.id,
      project_secret: project.project_secret,
      preview_secret: project.preview_secret,
      primary_origins: [origin],
      preview_origins: [],
      created_at: new Date().toISOString(),
    });
    await writeFile(join(dir, ".zitadel", "secret"), secret, { mode: 0o600 });
    return new CheckProject(
      {
        baseUrl,
        projectId: project.id,
        projectSecret: project.project_secret,
        publishableKey: project.preview_secret,
        origin,
        signal,
      },
      dir,
      host.apply,
    );
  }

  /**
   * Make `configDir` (a folder holding `.zitadel/`) the project's
   * configuration, as one change: copy it in, stage any referenced files
   * outside `.zitadel/`, point its connections at the double, and apply it.
   *
   * @param leaveOut - Files to apply it without, by their path in `configDir`.
   */
  async apply(
    configDir: string,
    idp: IdpDouble,
    label: string,
    leaveOut: string[] = [],
  ): Promise<string[]> {
    const target = join(this.dir, ".zitadel");
    const secret = await readFile(join(target, "secret"), "utf8");
    await this.clearWorkspace();
    await copyConfiguration(configDir, this.dir);
    await Promise.all(leaveOut.map((file) => rm(join(this.dir, file))));
    await writeFile(join(target, "secret"), secret, { mode: 0o600 });
    const variables = {
      ...(await disposableClientSecrets(target)),
      ...(await pointConnectionsAtDouble(target, idp)),
    };
    if (Object.keys(variables).length > 0) {
      await this.api().setVariables(this.target.projectId, variables);
    }
    try {
      const { warnings } = await this.applyConfig({
        dir: this.dir,
        baseUrl: this.target.baseUrl,
        projectId: this.target.projectId,
        projectSecret: this.target.projectSecret,
        message: `outcome check: ${label}`,
      });
      return warnings;
    } catch (error) {
      throw new ApplyError(
        label,
        error instanceof Error ? error.message : String(error),
        error instanceof ApplyRefusal ? error.fix : undefined,
      );
    }
  }

  /**
   * Create a user who holds exactly `holds`, through the API and not through
   * a sign-up: the state an import, an administrator or a sign-up under an
   * older configuration leaves someone in. `userType` is the `objectType` of
   * the schema people sign in with; the newest revision of it takes the user.
   */
  async seed(
    person: Person,
    holds: Holds,
    user: { userType: string; attributes: Record<string, unknown>; passwordLength?: LengthBounds },
  ): Promise<void> {
    const { projectId, origin } = this.target;
    const api = this.api();
    const schemas = await api.listSchemas.all(projectId);
    const schema = schemas.find((candidate) => candidate.schema.objectType === user.userType);
    if (!schema) {
      throw new Error(`the project has no user schema of type "${user.userType}"`);
    }
    const { id } = await api.createUser(projectId, {
      schema: schema.id,
      attributes: user.attributes,
    });
    if (holds.password) {
      await api.setUserPassword(projectId, id, {
        password: person.givePassword(user.passwordLength),
      });
    }
    if (holds.passkey) {
      // The relying party a browser on the app's origin would name.
      const ceremony = await api.createUserPasskeyRegistration(projectId, id, {
        rp_id: new URL(origin).hostname,
        rp_origins: [origin],
        username: person.email,
      });
      await api.completeUserPasskeyRegistration(projectId, id, ceremony.registration_id, {
        attestation: person.authenticator.create(ceremony.options),
      });
    }
    person.userId = id;
  }

  async dispose(): Promise<void> {
    await rm(this.dir, { recursive: true, force: true });
  }

  /** Remove everything from a previous apply except `zitadel.json`. */
  private async clearWorkspace(): Promise<void> {
    const entries = await readdir(this.dir).catch(() => [] as string[]);
    for (const entry of entries) {
      if (entry === "zitadel.json") {
        continue;
      }
      await rm(join(this.dir, entry), { recursive: true, force: true });
    }
  }

  /** The API as the project's own secret reaches it. */
  private api() {
    const { baseUrl, projectSecret, signal } = this.target;
    return createZitadelApi(new ZitadelClient({ baseUrl, token: projectSecret, signal }));
  }
}

export class ApplyError extends Error {
  readonly detail: string;
  /** What the apply suggests doing about it, when it suggests anything. */
  readonly fix: string | undefined;

  constructor(label: string, detail: string, fix?: string) {
    super(`applying ${label} was refused: ${detail}`);
    this.detail = detail;
    this.fix = fix;
  }
}

/**
 * Copy the configuration in `configDir` into `targetDir`: its `.zitadel/`,
 * less what is not configuration, and the files outside it that the
 * configuration references. Every link is copied as the file or folder it
 * names, never as a link: the copy is rewritten for the checks (connections
 * pointed at the double), and through a link that write would land in the
 * developer's own file.
 */
export async function copyConfiguration(configDir: string, targetDir: string): Promise<void> {
  const from = join(configDir, ".zitadel");
  await cp(from, join(targetDir, ".zitadel"), {
    recursive: true,
    dereference: true,
    filter: (source) => !NOT_CONFIGURATION.has(relative(from, source).split(sep)[0] ?? ""),
  });
  for (const rel of await externalReferencedFiles(configDir)) {
    const source = join(configDir, rel);
    const info = await stat(source).catch(() => undefined);
    if (!info?.isFile()) {
      continue;
    }
    const destination = join(targetDir, rel);
    await mkdir(dirname(destination), { recursive: true });
    await cp(source, destination, { dereference: true });
  }
}

/** A project variable as the API sets it. */
type Variables = Record<string, { value: string; secret: boolean }>;

/** A `${{ NAME }}` reference, as a confidential client names its secret. */
const VARIABLE_REFERENCE = /^\$\{\{ *([A-Za-z0-9_]{1,255}) *\}\}$/;

/**
 * A disposable value for every secret a confidential client names. The
 * developer's own project holds the real ones; the throwaway project holds
 * none, and an apply refuses a client whose secret variable has no value.
 * Nothing in a check signs in as the client, so any value does.
 */
export async function disposableClientSecrets(zitadelDir: string): Promise<Variables> {
  const variables: Variables = {};
  const dir = join(zitadelDir, "applications");
  const files = await readdir(dir).catch(() => [] as string[]);
  for (const file of files.filter((name) => name.endsWith(".json"))) {
    const parsed = JSON.parse(await readFile(join(dir, file), "utf8")) as {
      clients?: { secret?: unknown }[];
    };
    for (const client of Array.isArray(parsed.clients) ? parsed.clients : []) {
      const name = variableIn(client?.secret);
      if (name) {
        variables[name] = { value: randomBytes(32).toString("base64url"), secret: true };
      }
    }
  }
  return variables;
}

/** The addresses the contract takes for an issuer, and for an endpoint named beside it. */
export const ISSUER =
  /^(https:\/\/[^\s/?#]+|http:\/\/(localhost|127\.0\.0\.1)(:[0-9]+)?)(\/[^\s?#]*)?$/;
export const ENDPOINT =
  /^(https:\/\/[^\s/?#]+|http:\/\/(localhost|127\.0\.0\.1)(:[0-9]+)?)([/?][^\s#]*)?$/;

/** Where the double answers for each endpoint a connection can name itself. */
const ENDPOINTS = {
  authorization_endpoint: "/authorize",
  token_endpoint: "/token",
  userinfo_endpoint: "/userinfo",
  jwks_uri: "/jwks",
};

/**
 * Point every OIDC connection in the copy at the IdP double: its addresses
 * become the double's, and the variables it names get the double's
 * credentials. Everything else stays as the developer wrote it, and so does
 * an address or a credential that is missing or that a deploy refuses: the
 * apply then refuses the copy for the reason it would refuse the original.
 *
 * Rewrites the copy's files in place, so it must only ever be given a copy
 * made by {@link copyConfiguration}.
 *
 * @returns The variables the connections name, with the double's values.
 */
export async function pointConnectionsAtDouble(
  zitadelDir: string,
  idp: Pick<IdpDouble, "issuer">,
): Promise<Variables> {
  const variables: Variables = {};
  const dir = join(zitadelDir, "connections");
  const files = await readdir(dir).catch(() => [] as string[]);
  for (const file of files.filter((name) => name.endsWith(".json"))) {
    const path = join(dir, file);
    const parsed = JSON.parse(await readFile(path, "utf8")) as {
      slug?: unknown;
      oidc?: Record<string, unknown>;
    };
    const { oidc } = parsed;
    if (typeof oidc !== "object" || oidc === null) {
      continue;
    }
    const { issuer, client_id: clientId, client_secret: clientSecret } = oidc;
    const at = idp.issuer(
      typeof parsed.slug === "string" ? parsed.slug : "",
      typeof issuer === "string" ? issuer : "",
    );
    if (takes(ISSUER, issuer)) {
      oidc.issuer = at;
    }
    for (const [name, answers] of Object.entries(ENDPOINTS)) {
      if (takes(ENDPOINT, oidc[name])) {
        oidc[name] = at + answers;
      }
    }
    const id = variableIn(clientId);
    if (id) {
      variables[id] = { value: IdpDouble.clientId, secret: false };
    } else if (typeof clientId === "string" && /^(?!.*\$\{\{).{1,512}$/s.test(clientId)) {
      oidc.client_id = IdpDouble.clientId;
    }
    const secret = variableIn(clientSecret);
    if (secret) {
      variables[secret] = { value: IdpDouble.clientSecret, secret: true };
    }
    await writeFile(path, JSON.stringify(parsed, null, 2));
  }
  return variables;
}

const takes = (pattern: RegExp, address: unknown): boolean =>
  typeof address === "string" && pattern.test(address);

/** The variable a `${{ NAME }}` reference names. */
const variableIn = (value: unknown): string | undefined =>
  typeof value === "string" ? VARIABLE_REFERENCE.exec(value)?.[1] : undefined;
