import { cp, mkdir, mkdtemp, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { createZitadelApi, ZitadelClient } from "@zitadel/api/client";

import { runCli, tail } from "../cli";
import type { DriverTarget } from "./driver";
import { IdpDouble } from "./idp";
import type { Holds, Person } from "./journey";

/**
 * A throwaway project on the instance under test, holding a copy of the
 * configuration being checked. Each connection in the copy is pointed at the
 * IdP double; nothing else is changed, so what is checked is what the
 * developer wrote.
 */
export class CheckProject {
  readonly target: DriverTarget;
  readonly dir: string;

  private constructor(target: DriverTarget, dir: string) {
    this.target = target;
    this.dir = dir;
  }

  static async create(baseUrl: string, origin: string): Promise<CheckProject> {
    const api = createZitadelApi(new ZitadelClient({ baseUrl }));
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
      { baseUrl, projectId: project.id, projectSecret: project.project_secret, origin },
      dir,
    );
  }

  /**
   * Make `configDir` (a folder holding `.zitadel/`) the project's
   * configuration, as one change: copy it in, point its connections at the
   * double, and apply it with `zitadel deploy`.
   */
  async apply(configDir: string, idp: IdpDouble, label: string): Promise<string[]> {
    const target = join(this.dir, ".zitadel");
    const secret = await readFile(join(target, "secret"), "utf8");
    await rm(target, { recursive: true, force: true });
    await cp(join(configDir, ".zitadel"), target, {
      recursive: true,
      // The secret stays this project's; checks.json is read by the checks only.
      filter: (source) =>
        !source.endsWith(join(".zitadel", "secret")) &&
        !source.endsWith(join(".zitadel", "checks.json")),
    });
    await writeFile(join(target, "secret"), secret, { mode: 0o600 });
    const variables = await pointConnectionsAtDouble(target, idp);
    if (Object.keys(variables).length > 0) {
      const api = createZitadelApi(
        new ZitadelClient({ baseUrl: this.target.baseUrl, token: this.target.projectSecret }),
      );
      await api.setVariables(this.target.projectId, variables);
    }
    const result = await runCli({
      args: [
        "deploy",
        "--message",
        `outcome check: ${label}`,
        "--server",
        this.target.baseUrl,
        "--non-interactive",
        // The project is throwaway and the checks judge who is locked out;
        // deploy's own lockout question would stop them before they look.
        "--force",
        "--json",
        "-c",
        this.dir,
      ],
      // Throwaway deploys are not usage: keep them out of the CLI's analytics.
      env: { ZITADEL_TELEMETRY: "0" },
    });
    if (result.exitCode !== 0) {
      throw new ApplyError(label, describeDeployFailure(result.stdout, result.stderr));
    }
    return deployWarnings(result.stdout);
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
    const api = createZitadelApi(
      new ZitadelClient({ baseUrl: this.target.baseUrl, token: this.target.projectSecret }),
    );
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
}

export class ApplyError extends Error {
  readonly detail: string;

  constructor(label: string, detail: string) {
    super(`applying ${label} was refused: ${detail}`);
    this.detail = detail;
  }
}

export interface ConnectionInfo {
  slug: string;
  template?: string;
  claimMapping: Record<string, string>;
  verifiedClaims: Record<string, string | true>;
  /** The scopes the connection asks for; unset means the server's default. */
  scopes?: string[];
}

/** The OIDC connections a configuration declares, as the checks need them. */
export async function readConnections(configDir: string): Promise<ConnectionInfo[]> {
  const dir = join(configDir, ".zitadel", "idps");
  const files = await readdir(dir).catch(() => [] as string[]);
  const connections: ConnectionInfo[] = [];
  for (const file of files.filter((name) => name.endsWith(".json"))) {
    const parsed = JSON.parse(await readFile(join(dir, file), "utf8")) as {
      slug: string;
      protocol?: string;
      template?: string;
      claim_mapping?: Record<string, string>;
      verified_claims?: Record<string, string | true>;
      oidc?: { scopes?: string[] };
    };
    if (parsed.protocol === "oidc") {
      connections.push({
        slug: parsed.slug,
        template: parsed.template,
        claimMapping: parsed.claim_mapping ?? {},
        verifiedClaims: parsed.verified_claims ?? {},
        scopes: parsed.oidc?.scopes,
      });
    }
  }
  return connections;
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

/**
 * What deploy warned about on success, such as existing users the new
 * configuration leaves without a way to sign in: its own lockout scan.
 */
function deployWarnings(stdout: string): string[] {
  try {
    const envelope = JSON.parse(stdout) as { warnings?: unknown };
    return Array.isArray(envelope.warnings)
      ? envelope.warnings.filter((warning): warning is string => typeof warning === "string")
      : [];
  } catch {
    return [];
  }
}

function describeDeployFailure(stdout: string, stderr: string): string {
  try {
    const envelope = JSON.parse(stdout) as { message?: string; hint?: string; details?: unknown };
    return [envelope.message, envelope.hint].filter(Boolean).join(" ");
  } catch {
    return tail(stdout) || tail(stderr) || "no output";
  }
}
