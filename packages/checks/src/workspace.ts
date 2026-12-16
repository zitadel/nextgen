import { cp, mkdir, mkdtemp, readdir, readFile, rm, stat, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join, relative, sep } from "node:path";

import { createZitadelApi, ZitadelClient } from "@zitadel/api/client";

import { externalReferencedFiles } from "./configuration";
import type { DriverTarget } from "./driver";
import { IdpDouble } from "./idp";
import type { Holds, Person } from "./journey";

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
 * configuration being checked. Each connection in the copy is pointed at the
 * IdP double; nothing else is changed, so what is checked is what the
 * developer wrote.
 */
export class CheckProject {
  readonly target: DriverTarget;
  readonly dir: string;
  private readonly applyConfig: Apply;

  private constructor(target: DriverTarget, dir: string, applyConfig: Apply) {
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
      { baseUrl, projectId: project.id, projectSecret: project.project_secret, origin, signal },
      dir,
      host.apply,
    );
  }

  /**
   * Make `configDir` (a folder holding `.zitadel/`) the project's
   * configuration, as one change: copy it in, stage any referenced files
   * outside `.zitadel/`, point its connections at the double, and apply it.
   */
  async apply(configDir: string, idp: IdpDouble, label: string): Promise<string[]> {
    const target = join(this.dir, ".zitadel");
    const secret = await readFile(join(target, "secret"), "utf8");
    await this.clearWorkspace();
    const from = join(configDir, ".zitadel");
    await cp(from, target, {
      recursive: true,
      filter: (source) => !NOT_CONFIGURATION.has(relative(from, source).split(sep)[0] ?? ""),
    });
    await writeFile(join(target, "secret"), secret, { mode: 0o600 });
    await stageExternalReferences(configDir, this.dir);
    const variables = await pointConnectionsAtDouble(target, idp);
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
    user: { userType: string; attributes: Record<string, unknown>; passwordMinLength?: number },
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
        password: person.givePassword(user.passwordMinLength),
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

async function stageExternalReferences(configDir: string, targetDir: string): Promise<void> {
  for (const rel of await externalReferencedFiles(configDir)) {
    const source = join(configDir, rel);
    const info = await stat(source).catch(() => undefined);
    if (!info?.isFile()) {
      continue;
    }
    const destination = join(targetDir, rel);
    await mkdir(dirname(destination), { recursive: true });
    await cp(source, destination);
  }
}

async function pointConnectionsAtDouble(
  zitadelDir: string,
  idp: IdpDouble,
): Promise<Record<string, { value: string; secret: boolean }>> {
  const variables: Record<string, { value: string; secret: boolean }> = {};
  const dir = join(zitadelDir, "idps");
  const files = await readdir(dir).catch(() => [] as string[]);
  for (const file of files.filter((name) => name.endsWith(".json"))) {
    const path = join(dir, file);
    const parsed = JSON.parse(await readFile(path, "utf8")) as {
      slug: string;
      oidc?: Record<string, unknown>;
    };
    if (!parsed.oidc) {
      continue;
    }
    // A connection's credentials must be variables; the double's are fixed.
    const name = `OUTCOME_${parsed.slug.toUpperCase().replace(/[^A-Z0-9]/g, "_")}`;
    variables[`${name}_CLIENT_ID`] = { value: IdpDouble.clientId, secret: false };
    variables[`${name}_CLIENT_SECRET`] = { value: IdpDouble.clientSecret, secret: true };
    const { issuer, scopes, static_authorize_parameters, id_token_mapping, pkce } =
      parsed.oidc as Record<string, unknown>;
    parsed.oidc = {
      issuer: idp.issuer(parsed.slug, typeof issuer === "string" ? issuer : ""),
      client_id: `\${{ ${name}_CLIENT_ID }}`,
      client_secret: `\${{ ${name}_CLIENT_SECRET }}`,
      scopes,
      ...(static_authorize_parameters ? { static_authorize_parameters } : {}),
      ...(id_token_mapping !== undefined ? { id_token_mapping } : {}),
      ...(pkce !== undefined ? { pkce } : {}),
    };
    await writeFile(path, JSON.stringify(parsed, null, 2));
  }
  return variables;
}
