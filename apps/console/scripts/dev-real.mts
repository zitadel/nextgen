/**
 * The console's real-data dev loop: one command that boots a real Zitadel,
 * seeds it, and starts Vite against it.
 *
 * The console manages an instance, so its screens are only honest against a
 * real backend — `@zitadel/api-mock` has no user store, so a users list read
 * from it is a fiction. This script boots the packaged server (binary runtime +
 * SQLite by default, no Docker) via `@zitadel/testing`, bootstraps a project
 * with the default schema and login flow, seeds users, and then starts
 * `@zitadel/console#dev` with the dev proxy pointed at that instance:
 *
 *   CONSOLE_BACKEND_URL     -> the booted instance
 *
 * The console takes the project it signs into from the instance's
 * `/console/runtime.json`, as it does in production: the seeded project here,
 * the platform project in claim mode (`NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT`
 * below decides which). Nothing pins it on the client.
 *
 * The browser authenticates with the dev user's session cookie alone, as the
 * embedded console does (#1300); the dev user is assigned admin on the seeded
 * project below, which is what lets it see and manage that project. The
 * project secret, captured from `POST /projects` by the testkit's boot
 * contract (root ADR 053 §9), is used only here, server-side, to seed and to
 * write that role assignment — it never reaches the proxy or the browser. `--seed-only`
 * prints the variables for a separately-started dev server.
 *
 * The instance is ephemeral: each run gets a fresh database and re-seeds, so
 * the users list looks identical every time (good for design work) at the cost
 * of signing in again after a restart. Persisting the instance across runs is
 * deliberately out of scope here — it needs the project secret stored between
 * runs and existing-state detection.
 *
 * `--seed-only` boots, seeds, prints the handle, and exits without Vite, for
 * pointing a separately-running console (or curl) at a fresh instance.
 */
import { spawn } from "node:child_process";
import { access, mkdir, writeFile } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { apiBaseUrl } from "@zitadel/api/runtime/base-url";
import { startLocalZitadel, type LocalZitadel, type SeededUser } from "@zitadel/testing";

const appDir = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const workspaceRoot = resolve(appDir, "../..");

const consoleOrigin = process.env.CONSOLE_DEV_ORIGIN ?? "http://localhost:5174";
const port = Number(process.env.CONSOLE_DEV_ZITADEL_PORT ?? 8094);
const configuredServerBinary = process.env.ZITADEL_SERVER_BINARY;
const serverBinary = configuredServerBinary || join(workspaceRoot, "dist", "server", "nextgen");
const seedOnly = process.argv.includes("--seed-only");
/**
 * Claim mode boots the deployment's *platform* project and points the console
 * at it, which is what `claim/complete` authenticates against — without it the
 * claim page can render but never finish, because the console's session belongs
 * to the seeded project instead. Opt-in, not the default: making
 * `proj_platform` the deployment's default project is exactly the
 * standalone-semantics change the demo and embedded suites must not see (see
 * `e2e/journey/scripts/run-local.mjs`).
 */
const claimMode = process.argv.includes("--claim");

/** The well-known platform project id (`domain.PlatformProjectID`). */
const PLATFORM_PROJECT_ID = "proj_platform";

// Read by the server through the CLI's `start`, which inherits this process's
// environment (`packages/testing/src/cli.ts` merges `process.env`). Set either
// way: `zitadel start` bootstraps the platform project by default, and that
// pins the console's default project to `proj_platform` — which would leave
// DEV_USER, seeded in the project this script bootstraps, unable to sign in.
process.env.NEXTGEN_PLATFORM_BOOTSTRAP_PROJECT = claimMode ? "true" : "false";
// The browser opens the console on the Vite dev server, so the server counts it
// as one of its console origins: a project that does not list it, the platform
// project included, serves it the newest primary deployment, and its own Origin
// reaches the server as is, for passkeys and SSO return targets alike.
process.env.NEXTGEN_SERVER_CONSOLE_ORIGINS ??= consoleOrigin;

/**
 * The account you sign in as. Fixed rather than random so the credentials stay
 * the same across restarts and can live in a password manager.
 */
const DEV_USER = {
  email: process.env.CONSOLE_DEV_EMAIL ?? "dev@zitadel.local",
  password: process.env.CONSOLE_DEV_PASSWORD ?? "Console-dev-1",
} as const;

/**
 * Extra users so list screens have something to page, sort, and filter. Names
 * are stable so a screenshot diff between runs reflects code changes, not
 * reshuffled fixture data.
 *
 * `givenName`/`familyName` need the `consumer` use case below — the shipped
 * `minimal` schema is email-only and would reject them.
 */
const EXTRA_USERS: ReadonlyArray<{ email: string; givenName: string; familyName: string }> = [
  { email: "ada.lovelace@example.com", givenName: "Ada", familyName: "Lovelace" },
  { email: "alan.turing@example.com", givenName: "Alan", familyName: "Turing" },
  { email: "grace.hopper@example.com", givenName: "Grace", familyName: "Hopper" },
  { email: "katherine.johnson@example.com", givenName: "Katherine", familyName: "Johnson" },
  { email: "linus.torvalds@example.com", givenName: "Linus", familyName: "Torvalds" },
  { email: "margaret.hamilton@example.com", givenName: "Margaret", familyName: "Hamilton" },
  { email: "radia.perlman@example.com", givenName: "Radia", familyName: "Perlman" },
  { email: "barbara.liskov@example.com", givenName: "Barbara", familyName: "Liskov" },
];

if (configuredServerBinary) {
  await access(serverBinary).catch(() => {
    console.error(`[console-dev-real] server binary not found at ${serverBinary}`);
    process.exit(1);
  });
} else {
  // Build the embedded server binary, for a direct `pnpm run dev:real`;
  // `turbo run dev:real` has built it already (turbo.json).
  await new Promise<void>((resolveBuild, rejectBuild) => {
    const build = spawn("turbo", ["run", "@zitadel/server#build"], {
      cwd: workspaceRoot,
      stdio: "inherit",
    });
    build.on("error", rejectBuild);
    build.on("close", (code, signal) => {
      if (code === 0) {
        resolveBuild();
        return;
      }
      const detail = signal ? `signal ${signal}` : `exit ${code}`;
      rejectBuild(new Error(`turbo run @zitadel/server#build failed with ${detail}`));
    });
  });
}

// Signal handlers close over this before the asynchronous boot assigns it.
let zitadel: LocalZitadel | undefined;
let stopping: Promise<void> | undefined;

function shutdown(code: number): Promise<void> {
  stopping ??= (async () => {
    try {
      await zitadel?.stop();
    } catch (error) {
      console.error(`[console-dev-real] stop failed: ${(error as Error).message}`);
      code = 1;
    }
    process.exit(code);
  })();
  return stopping;
}

for (const signal of ["SIGTERM", "SIGINT"] as const) {
  process.on(signal, () => void shutdown(0));
}

console.log(`[console-dev-real] booting a real instance on port ${port} …`);
zitadel = await startLocalZitadel({
  port,
  // The backend's origin check rejects forwarded requests from unregistered
  // origins, and the Vite dev server is the origin the browser will use.
  appOrigins: [consoleOrigin],
  serverBinary,
  projectName: "console-dev",
  // `consumer` widens the user schema to email + givenName + familyName, so
  // seeded users carry real names instead of an email-only stub.
  useCase: "consumer",
});

const seeded: SeededUser[] = [];
try {
  seeded.push(await zitadel.seedUser(DEV_USER));
  const extraUserAt = (index: number): (typeof EXTRA_USERS)[number] => {
    const user = EXTRA_USERS[index];
    if (!user) throw new Error(`[console-dev-real] no seed user at index ${index}`);
    return user;
  };
  seeded.push(
    ...(await zitadel.seedUsers(EXTRA_USERS.length, {
      email: (index) => extraUserAt(index).email,
      attributes: (index) => {
        const { email: _email, ...attributes } = extraUserAt(index);
        return attributes;
      },
    })),
  );
} catch (error) {
  console.error(`[console-dev-real] seeding failed: ${(error as Error).message}`);
  await shutdown(1);
}

/**
 * The seeded accounts, for `scripts/dev-real-add-project.mts`: it assigns a role to one
 * of them on another project and needs its id. Nothing else can hand that
 * over — the dev proxy holds no credential (#1300) and the project secret
 * stays in this process. Ids and emails only; overwritten on every run.
 */
const DEV_REAL_USERS_FILE = join(appDir, ".dev-real", "users.json");
await mkdir(dirname(DEV_REAL_USERS_FILE), { recursive: true });
await writeFile(
  DEV_REAL_USERS_FILE,
  JSON.stringify(
    seeded.map(({ id, email }) => ({ id, email })),
    null,
    2,
  ),
);

const { baseUrl, projectId, projectSecret } = zitadel.handle;
/** Where the instance serves the API: under `/api/v1` (ADR 077). */
const api = apiBaseUrl(baseUrl);

/**
 * Makes the dev account an admin of the seeded project.
 *
 * The console authenticates with the dev user's session cookie alone, so this
 * role assignment is what every screen reads through: without it the dev user sees "No
 * projects" and every list answers 404. Skipped in claim mode, where claiming
 * is what is meant to produce the access. Best-effort: a failure is reported,
 * not fatal.
 */
async function assignDevUserAdmin(userId: string): Promise<boolean> {
  try {
    const query = new URLSearchParams({ project_id: projectId });
    const response = await fetch(`${api}/role_assignments?${query.toString()}`, {
      method: "POST",
      headers: { authorization: `Bearer ${projectSecret}`, "content-type": "application/json" },
      body: JSON.stringify({ user: { user_id: userId }, role: "admin" }),
      signal: AbortSignal.timeout(5_000),
    });
    return response.ok;
  } catch {
    return false;
  }
}

const devUser = seeded[0];
if (!claimMode && devUser && !(await assignDevUserAdmin(devUser.id))) {
  console.warn(
    "[console-dev-real] could not assign the dev user admin on the project; the console will show no project and its lists will answer 404.",
  );
}

/**
 * An identity provider connection and the schemas around it, so the
 * Authentication screen renders against real data: a `google` connection, a
 * `Customer users` schema that lists it, and an `Employees` schema that lists
 * no provider. The Sign-in methods tab then shows Google allowed by one schema
 * and the plain methods by several, and the connection's "Used by" names one.
 *
 * Both schemas are the bootstrapped one with their own type, title and methods,
 * so they carry the properties the seeded users already validate against.
 * `Employees` adds an optional boolean and integer, and one employee is seeded
 * with both set, so the user page shows a switch and a number field. The
 * client id and secret are `${{ VAR }}` references to placeholder variables
 * (`seedVariables`), so the connection renders but cannot complete a sign-in,
 * which nothing here asks of it. Best-effort, like the role assignment: a failure costs
 * the screen its data, not the instance.
 */
const EMPLOYEE_EMAIL = "employee@zitadel.local";
/** The revision the seeded connection was created as; a release pins it. */
let idpRevisionId: string | null = null;

async function seedAuthentication(): Promise<boolean> {
  const headers = {
    authorization: `Bearer ${projectSecret}`,
    "content-type": "application/json",
  };
  const scoped = (path: string, extra: Record<string, string> = {}) =>
    `${api}${path}?${new URLSearchParams({ project_id: projectId, ...extra }).toString()}`;
  const post = (path: string, body: unknown) =>
    fetch(scoped(path), {
      method: "POST",
      headers,
      body: JSON.stringify(body),
      signal: AbortSignal.timeout(5_000),
    });
  try {
    const idp = await post("/connections", {
      connection: {
        slug: "google",
        protocol: "oidc",
        template: "google",
        display_name: "Google",
        claim_mapping: { email: "email", givenName: "given_name", familyName: "family_name" },
        verified_claims: { email: "email_verified" },
        oidc: {
          issuer: "https://accounts.google.com",
          client_id: "${{ GOOGLE_CLIENT_ID }}",
          client_secret: "${{ GOOGLE_CLIENT_SECRET }}",
          scopes: ["openid", "profile", "email"],
        },
      },
    });
    if (!idp.ok) return false;
    idpRevisionId = ((await idp.json()) as { revision_id: string }).revision_id;

    const list = await fetch(scoped("/schemas", { kind: "user-schema", revisions: "latest" }), {
      headers,
      signal: AbortSignal.timeout(5_000),
    });
    if (!list.ok) return false;
    const { schemas } = (await list.json()) as {
      schemas: Array<{ schema: Record<string, unknown> }>;
    };
    const base = schemas[0]?.schema;
    if (!base) return false;
    // A fresh `$id` and `objectType` each: `objectType` is what makes a
    // document a schema rather than a revision of the bootstrapped one.
    const { $id: _id, ...document } = base;
    const methods = (document["x-auth-methods"] ?? {}) as Record<string, unknown>;
    const properties = (document.properties ?? {}) as Record<string, unknown>;

    const customers = await post("/schemas", {
      ...document,
      kind: "user-schema",
      objectType: "customer-user",
      title: "Customer users",
      "x-auth-methods": { ...methods, sso: { enabled: true, providers: ["google"] } },
    });
    const employees = await post("/schemas", {
      ...document,
      kind: "user-schema",
      objectType: "employee",
      title: "Employees",
      "x-auth-methods": { ...methods, sso: { enabled: false } },
      properties: {
        ...properties,
        newsletter: { type: "boolean", title: "Newsletter" },
        deskNumber: { type: "integer", title: "Desk number" },
      },
    });
    if (!customers.ok || !employees.ok) return false;
    const { id: schema } = (await employees.json()) as { id: string };
    // Its own warning: the provider and schemas above are seeded either way.
    const employee = await post("/users", {
      schema,
      attributes: {
        email: EMPLOYEE_EMAIL,
        givenName: "Evelyn",
        familyName: "Berezin",
        newsletter: true,
        deskNumber: 42,
      },
    }).catch(() => undefined);
    if (!employee?.ok) {
      console.warn(
        `[console-dev-real] could not seed ${EMPLOYEE_EMAIL}; the user page has no boolean or number field to show.`,
      );
    }
    return true;
  } catch {
    return false;
  }
}

if (!claimMode && !(await seedAuthentication())) {
  console.warn(
    "[console-dev-real] could not seed the identity provider and its schemas; the Authentication screen will have no connection to show.",
  );
}

/**
 * A schema named by a URI in two revisions, with a user on the older one, so
 * the revision pickers and the Users revision filter show the id shapes the
 * minted schemas above never do: a long `$id` that holds an underscore, which
 * a menu and a 375px trigger have to cut, and a history with an `In use`
 * revision that is not the latest. Best-effort, like the schemas above.
 */
const PARTNER_SCHEMA_ID = (version: string) =>
  `https://partners.example/user_schemas/partner/${version}/partner-profile.schema.json`;

async function seedSchemaRevisions(): Promise<boolean> {
  const headers = {
    authorization: `Bearer ${projectSecret}`,
    "content-type": "application/json",
  };
  const scoped = (path: string, extra: Record<string, string> = {}) =>
    `${api}${path}?${new URLSearchParams({ project_id: projectId, ...extra }).toString()}`;
  const post = (path: string, body: unknown) =>
    fetch(scoped(path), {
      method: "POST",
      headers,
      body: JSON.stringify(body),
      signal: AbortSignal.timeout(5_000),
    });
  try {
    const list = await fetch(scoped("/schemas", { kind: "user-schema", revisions: "latest" }), {
      headers,
      signal: AbortSignal.timeout(5_000),
    });
    if (!list.ok) return false;
    const { schemas } = (await list.json()) as {
      schemas: Array<{ schema: Record<string, unknown> }>;
    };
    const base = schemas[0]?.schema;
    if (!base) return false;
    const properties = (base.properties ?? {}) as Record<string, unknown>;
    // Same object type, so the second is a revision of the first.
    const revision = (version: string, extra: Record<string, unknown> = {}) =>
      post("/schemas", {
        ...base,
        $id: PARTNER_SCHEMA_ID(version),
        kind: "user-schema",
        objectType: "partner",
        title: "Partners",
        properties: { ...properties, ...extra },
      });
    const older = await revision("v1");
    if (!older.ok) return false;
    const newer = await revision("v2", { company: { type: "string", title: "Company" } });
    if (!newer.ok) return false;
    const user = await post("/users", {
      schema: PARTNER_SCHEMA_ID("v1"),
      attributes: { email: "partner@zitadel.local", givenName: "Pat", familyName: "Partner" },
    });
    return user.ok;
  } catch {
    return false;
  }
}

if (!claimMode && !(await seedSchemaRevisions())) {
  console.warn(
    "[console-dev-real] could not seed the Partners schema revisions; the revision pickers show no URI ids.",
  );
}

/**
 * A `Contractors` schema whose identifier and display name sit inside an object,
 * with one user on it, so the forms and the Users list show what the flat schemas
 * above never do: a nested `x-identifier` (`contact.email`), an object group, an
 * array and a nullable property. It carries its own properties instead of the
 * bootstrapped ones, and drops their `x-display`, which would name a property it
 * no longer has. Best-effort, like the schemas above.
 */
async function seedNestedSchema(): Promise<boolean> {
  const headers = {
    authorization: `Bearer ${projectSecret}`,
    "content-type": "application/json",
  };
  const scoped = (path: string, extra: Record<string, string> = {}) =>
    `${api}${path}?${new URLSearchParams({ project_id: projectId, ...extra }).toString()}`;
  const post = (path: string, body: unknown) =>
    fetch(scoped(path), {
      method: "POST",
      headers,
      body: JSON.stringify(body),
      signal: AbortSignal.timeout(5_000),
    });
  try {
    const list = await fetch(scoped("/schemas", { kind: "user-schema", revisions: "latest" }), {
      headers,
      signal: AbortSignal.timeout(5_000),
    });
    if (!list.ok) return false;
    const { schemas } = (await list.json()) as {
      schemas: Array<{ schema: Record<string, unknown> }>;
    };
    const base = schemas[0]?.schema;
    if (!base) return false;
    const { $id: _id, "x-display": _display, ...document } = base;
    const schema = await post("/schemas", {
      ...document,
      kind: "user-schema",
      objectType: "contractor",
      title: "Contractors",
      "x-identifier": "contact.email",
      "x-display": ["contact.name"],
      required: ["contact", "skills", "manager"],
      properties: {
        contact: {
          type: "object",
          title: "Contact",
          description: "They sign in with this email.",
          required: ["email"],
          properties: {
            email: { type: "string", format: "email", title: "Email", "x-unique": "project" },
            name: { type: "string", title: "Name" },
          },
        },
        preferences: {
          type: "object",
          title: "Preferences",
          properties: {
            nickname: { type: "string", title: "Nickname" },
            newsletter: { type: "boolean", title: "Newsletter" },
          },
        },
        skills: { type: "array", title: "Skills", minItems: 1, items: { type: "string" } },
        manager: { type: ["string", "null"], title: "Manager" },
      },
    });
    if (!schema.ok) return false;
    const { id } = (await schema.json()) as { id: string };
    const user = await post("/users", {
      schema: id,
      attributes: {
        contact: { email: "contractor@zitadel.local", name: "Casey Contractor" },
        preferences: { nickname: "casey", newsletter: false },
        skills: ["design", "research"],
        manager: null,
      },
    });
    return user.ok;
  } catch {
    return false;
  }
}

if (!claimMode && !(await seedNestedSchema())) {
  console.warn(
    "[console-dev-real] could not seed the Contractors schema; no screen shows a nested identifier.",
  );
}

/**
 * Two variables, so a project's Settings draw the Variables and Secrets table:
 * a plain value that differs per kind and a secret, under the names the seeded
 * connection references. Set before the releases are deployed: a deployment is
 * refused when its release names a variable its kind has no value for.
 * Best-effort, like the rest.
 */
async function seedVariables(): Promise<boolean> {
  const set = (kind: "primary" | "preview", body: Record<string, unknown>) =>
    fetch(`${api}/variables?${new URLSearchParams({ project_id: projectId, kind }).toString()}`, {
      method: "PATCH",
      headers: { authorization: `Bearer ${projectSecret}`, "content-type": "application/json" },
      body: JSON.stringify(body),
      signal: AbortSignal.timeout(5_000),
    }).then((response) => response.ok);
  try {
    // One kind at a time: both write the same project's variables.
    const primary = await set("primary", {
      GOOGLE_CLIENT_ID: "prod-client-123",
      GOOGLE_CLIENT_SECRET: { value: "dev-real-primary", secret: true },
    });
    const preview = await set("preview", {
      GOOGLE_CLIENT_ID: "preview-client-456",
      GOOGLE_CLIENT_SECRET: { value: "dev-real-preview", secret: true },
    });
    return primary && preview;
  } catch {
    return false;
  }
}

if (!claimMode && !(await seedVariables())) {
  console.warn(
    "[console-dev-real] could not seed variables; the project's Variables and Secrets card may miss values and a seeded release may not deploy.",
  );
}

/**
 * Two registered applications, so Applications lists rows: `shop` with seven
 * clients, more than a row names before folding the rest into `+N`, and
 * `partner-portal` with one. Best-effort, like the rest.
 */
async function seedApplications(): Promise<boolean> {
  const register = (slug: string, clients: string[]) =>
    fetch(`${api}/applications?${new URLSearchParams({ project_id: projectId }).toString()}`, {
      method: "POST",
      headers: { authorization: `Bearer ${projectSecret}`, "content-type": "application/json" },
      body: JSON.stringify({
        application: {
          slug,
          name: slug,
          clients: clients.map((client) => ({
            slug: client,
            type: "confidential",
            grant_types: ["authorization_code"],
            redirect_uris: [`https://${client}.${slug}.example/callback`],
          })),
        },
      }),
      signal: AbortSignal.timeout(5_000),
    }).then((response) => response.ok);
  try {
    const shop = await register("shop", ["web", "ios", "android", "admin", "api", "worker", "mcp"]);
    const portal = await register("partner-portal", ["web"]);
    return shop && portal;
  } catch {
    return false;
  }
}

if (!claimMode && !(await seedApplications())) {
  console.warn("[console-dev-real] could not seed applications; Applications will list none.");
}

/**
 * Releases pinning the project's configuration, and their deployments, so the
 * release and deployment screens render against real data: one built from a
 * clean tree with a message, pinning the newest revision of every user schema
 * and login flow seeded above, the identity provider connection and a
 * branding revision; one from a dirty tree without a message, pinning the
 * flows and the schemas they sign into; and that one again with OAuth on. The
 * build that publishes the OAuth settings makes a release of its own too.
 * Releases are otherwise only ever built by the CLI from a repository.
 * Best-effort, like the rest: a failure costs the screens their rows, not the
 * instance, and the warning says why.
 */
async function seedReleases(): Promise<string | null> {
  const headers = { authorization: `Bearer ${projectSecret}`, "content-type": "application/json" };
  const scoped = (path: string, extra: Record<string, string> = {}) =>
    `${baseUrl}${path}?${new URLSearchParams({ project_id: projectId, ...extra }).toString()}`;
  const list = async <T,>(
    path: string,
    key: string,
    extra: Record<string, string>,
  ): Promise<T[]> => {
    const response = await fetch(scoped(path, extra), {
      headers,
      signal: AbortSignal.timeout(5_000),
    });
    if (!response.ok) throw new Error(`GET ${path} answered ${response.status}`);
    return ((await response.json()) as Record<string, T[]>)[key] ?? [];
  };
  try {
    const latest = { revisions: "latest" };
    const [schemas, flows] = await Promise.all([
      list<{ id: string; schema: { objectType?: string } }>("/schemas", "schemas", latest),
      list<{ id: string; flow_definition: { user_schema?: string } }>(
        "/flow_definitions",
        "flow_definitions",
        latest,
      ),
    ]);
    const schemaPointers = schemas.map(({ id }) => ({ kind: "schema", revision_id: id }));
    const flowPointers = flows.map(({ id }) => ({ kind: "flow_definition", revision_id: id }));
    // A release must pin every handle its revisions name: the schema each
    // flow signs into, and the provider the customer schema allows.
    const signedInto = new Set(flows.map((flow) => flow.flow_definition.user_schema));
    const flowSchemaPointers = schemas
      .filter((schema) => signedInto.has(schema.schema.objectType))
      .map(({ id }) => ({ kind: "schema", revision_id: id }));
    const idpPointers = idpRevisionId ? [{ kind: "idp", revision_id: idpRevisionId }] : [];
    const post = async <T,>(path: string, body: unknown): Promise<T> => {
      const response = await fetch(scoped(path), {
        method: "POST",
        headers,
        body: JSON.stringify(body),
        signal: AbortSignal.timeout(5_000),
      });
      if (!response.ok) {
        throw new Error(`POST ${path} answered ${response.status}: ${await response.text()}`);
      }
      return (await response.json()) as T;
    };
    // Nothing seeds a branding revision, and a release that pins none has no
    // Branding group to show; one revision of the bundled template is enough.
    const branding = await post<{ id: string }>("/branding", { layout: "split" });
    const first = await post<{ id: string }>("/releases", {
      pointers: [
        ...schemaPointers,
        ...flowPointers,
        ...idpPointers,
        { kind: "branding", revision_id: branding.id },
      ],
      message: "Add phone_number to human-user",
      git_sha: "4a5b268343c0ffee0123456789abcdef01234567",
    });
    const second = await post<{ id: string }>("/releases", {
      pointers: [...flowSchemaPointers, ...flowPointers],
      git_sha: "9f2c1a7b4e83d05f6c2b19ae7d430f821c6b5de9",
      git_dirty: true,
    });
    // Where the releases went: two primary origins and a preview pattern,
    // then the first release to primary, the second after it (so the first
    // reads as superseded), and the first again to a preview URL. Loopback
    // stays admitted without a pattern, so the console itself is unaffected.
    const origins = `/projects/${projectId}/origins`;
    await post(origins, { pattern: "https://app.acme.com", kind: "primary" });
    await post(origins, { pattern: "https://www.acme.com", kind: "primary" });
    await post(origins, { pattern: "https://*-acmeinc.vercel.app", kind: "preview" });
    await post("/deployments", { release_id: first.id, targets: "primary" });
    await post("/deployments", { release_id: second.id, targets: "primary" });
    await post("/deployments", {
      release_id: first.id,
      targets: ["https://acme-k3x9v2-acmeinc.vercel.app"],
      ttl: "P7D",
    });
    // The second release again with the OAuth authorization server on, live
    // on the primary origins, so the origins show their issuer URLs and a
    // deploy or rollback to the second release warns that OAuth goes off.
    // OAuth settings are published only by a build. A primary origin added
    // after it has no live deployment.
    const built = await post<{ pointers: { kind: string; revision_id: string }[] }>(
      "/releases/build",
      { bundle: { oauth: { enabled: true } } },
    );
    const oauth = built.pointers.find((pointer) => pointer.kind === "oauth");
    if (oauth === undefined) throw new Error("the OAuth build pinned no OAuth settings");
    const third = await post<{ id: string }>("/releases", {
      pointers: [
        ...flowSchemaPointers,
        ...flowPointers,
        { kind: "oauth", revision_id: oauth.revision_id },
      ],
      message: "Turn on the OAuth authorization server",
    });
    await post("/deployments", { release_id: third.id, targets: "primary" });
    await post(origins, { pattern: "https://staging.acme.com", kind: "primary" });
    return null;
  } catch (error) {
    return error instanceof Error ? error.message : String(error);
  }
}

const releaseSeedFailure = claimMode ? null : await seedReleases();
if (releaseSeedFailure !== null) {
  console.warn(
    `[console-dev-real] could not seed releases (${releaseSeedFailure}); the release and deployment screens will have no rows to show.`,
  );
}

// Claim mode signs in against the platform project, because that is the only
// session `claim/complete` accepts; bootstrapping it makes it the project
// `runtime.json` names. The seeded users stay in the project being claimed —
// they are its app's users, not the human doing the claiming, who registers
// through the claim page itself.

/**
 * A claim link for the seeded project, so claim mode lands on something
 * openable instead of leaving the reader to mint one. Best-effort: a failure
 * costs the link, not the instance.
 */
async function mintClaimUrl(): Promise<string | null> {
  try {
    const response = await fetch(`${api}/projects/${projectId}/claim/init`, {
      method: "POST",
      headers: { authorization: `Bearer ${projectSecret}`, "content-type": "application/json" },
      body: "{}",
      // A hung endpoint must not hold the dev server hostage for a
      // convenience link.
      signal: AbortSignal.timeout(5_000),
    });
    if (!response.ok) return null;
    const { challenge_id } = (await response.json()) as { challenge_id?: string };
    if (!challenge_id) return null;
    // The server builds claim_url from its configured console base, which is
    // not this dev server; rebuild it against the origin actually being served.
    const query = new URLSearchParams({ challenge_id, project_id: projectId });
    return `${consoleOrigin}/claim?${query.toString()}`;
  } catch {
    return null;
  }
}

const claimUrl = claimMode ? await mintClaimUrl() : null;

console.log(
  [
    "",
    "  ┌─ console dev (real backend) ──────────────────────────────",
    `  │  instance   ${baseUrl}`,
    `  │  project    ${projectId}`,
    `  │  users      ${seeded.length} seeded`,
    ...(claimMode ? [] : [`  │             + ${EMPLOYEE_EMAIL}, no password (cannot sign in)`]),
    "  │",
    `  │  sign in at ${consoleOrigin}/login`,
    `  │    email     ${DEV_USER.email}`,
    `  │    password  ${DEV_USER.password}`,
    ...(claimMode
      ? [
          "  │",
          `  │  claim mode: console signs in to ${PLATFORM_PROJECT_ID}, so the`,
          "  │  seeded credentials above do not exist there — register on the",
          "  │  claim page instead. After the claim the console selects the",
          "  │  claimed project; until then there is no project to show.",
          ...(claimUrl
            ? ["  │", `  │  claim       ${claimUrl}`]
            : ["  │", "  │  claim       could not mint a link; see claim/init"]),
        ]
      : []),
    "  └───────────────────────────────────────────────────────────",
    "",
  ].join("\n"),
);

if (seedOnly) {
  // Hand the instance's address to the separately-started dev server. No
  // credential and no project: the console reads the project from the
  // instance's runtime document, and the dev user's session cookie does the
  // rest.
  console.log(
    [
      "[console-dev-real] --seed-only: instance stays up, Ctrl-C to stop.",
      "  point a console dev server at it:",
      "",
      `    CONSOLE_BACKEND_URL=${baseUrl} \\`,
      "    corepack pnpm --filter @zitadel/console dev",
      "",
    ].join("\n"),
  );
  setInterval(() => {
    /* keep the event loop alive */
  }, 60_000);
} else {
  // `--port` from the origin: everything else here honours CONSOLE_DEV_ORIGIN,
  // and without this vite stays pinned to its config's 5174 and a second
  // worktree collides with the first. Passed to the `dev` script rather than
  // around it, so future flags on that script still apply here. No `--`
  // separator: pnpm swallows the args with one and vite never sees them.
  const consolePort = new URL(consoleOrigin).port;
  const viteArgs = ["pnpm", "--filter", "@zitadel/console", "dev"];
  if (consolePort) viteArgs.push("--port", consolePort);
  const vite = spawn("corepack", viteArgs, {
    cwd: workspaceRoot,
    stdio: "inherit",
    env: {
      ...process.env,
      CONSOLE_BACKEND_URL: baseUrl,
    },
  });
  vite.on("exit", (code) => void shutdown(code ?? 0));
}
