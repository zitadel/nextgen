#!/usr/bin/env node
// The Team connections demo (README.md beside this file).
//   node demo/team-connections/run.mjs        set up on the first run, then start everything
//   node demo/team-connections/run.mjs reset  delete Maya, so her next sign-in registers her again
import { spawn, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, openSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { connect } from "node:net";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { parseEnv } from "node:util";

const demoDir = fileURLToPath(new URL(".", import.meta.url));
const repoRoot = join(demoDir, "../..");
const stateDir = join(demoDir, "state");
const statePath = join(stateDir, "demo.json");
const cliBin = join(repoRoot, "apps/cli/bin/run.js");

const MAYA = { username: "maya", email: "maya@acme.example", password: "acme-demo-pass" };
// The mock provider's client: fixed demo values, not a real credential.
const MOCK_CLIENT = { id: "acme-demo", secret: "acme-demo-secret" };
const SLUG = "acme-okta";
// Raise it when the setup changes, so an older saved setup is not reused.
const STATE_VERSION = 2;

const children = [];
let stopping = false;
// Set once this run starts the local server, so only such a run stops it.
let ownsServer = false;

if (process.argv[2] === "reset") {
  await reset();
} else {
  await up();
}

async function up() {
  checkTools();
  const saved = existsSync(statePath) ? JSON.parse(readFileSync(statePath, "utf8")) : null;
  if (saved && saved.version !== STATE_VERSION) {
    fail(
      `The saved setup in ${stateDir} is from an older version of the demo. Delete that folder and run the demo again.`,
    );
  }
  // A saved setup keeps its ports: the connection and the project's origin name them.
  const ports = saved?.ports ?? {
    app: Number(process.env.DEMO_APP_PORT ?? 3020),
    server: Number(process.env.DEMO_SERVER_PORT ?? 8780),
    mock: Number(process.env.DEMO_MOCK_PORT ?? 8781),
  };
  const appUrl = `http://localhost:${ports.app}`;
  const issuer = `http://127.0.0.1:${ports.mock}/`;
  const portNames = saved ? ["app", "mock"] : ["app", "mock", "server"];
  for (const name of portNames) {
    if (await inUse(ports[name])) {
      fail(
        `Port ${ports[name]} (${name}) is taken. Stop what uses it${saved ? "" : `, or set DEMO_${name.toUpperCase()}_PORT`} and run the demo again.`,
      );
    }
  }

  log("building the mock provider and the SDK");
  run(join(repoRoot, "node_modules/.bin/turbo"), [
    "run",
    "build",
    "--filter=oidc-mock",
    "--filter=@zitadel/sdk-next",
    "--output-logs=errors-only",
  ]);

  if (!saved && existsSync(stateDir)) {
    log("an earlier setup did not finish: starting over");
    spawnSync(process.execPath, [cliBin, "stop", "--cwd", stateDir, "--non-interactive"], {
      stdio: "ignore",
    });
    rmSync(stateDir, { recursive: true, force: true });
  }
  mkdirSync(stateDir, { recursive: true });
  ownsServer = true;
  process.on("SIGINT", () => shutdown(0));
  process.on("SIGTERM", () => shutdown(0));

  log(`starting the local server on port ${ports.server} (the first build takes a few minutes)`);
  run(process.execPath, [
    "scripts/run-cli.mjs",
    "start",
    "--port",
    String(ports.server),
    "--cwd",
    stateDir,
    "--non-interactive",
  ]);

  log(`starting the mock provider "Acme Okta" at ${issuer}`);
  const mock = startChild(join(repoRoot, "tools/oidc-mock/dist/oidc-mock"), [], "oidc-mock.log", {
    PORT: String(ports.mock),
    ISSUER: issuer,
    REDIRECT_URI: `${appUrl}/__nextgen/idp/${SLUG}/callback`,
    CLIENT_ID: MOCK_CLIENT.id,
    CLIENT_SECRET: MOCK_CLIENT.secret,
    USERS_FILE: join(demoDir, "users.json"),
  });
  await waitFor(`${issuer}.well-known/openid-configuration`, "The mock provider", mock);

  const state = saved ?? (await setUp(ports, appUrl, issuer));
  const env = projectEnv();

  log(`starting demo-next at ${appUrl}`);
  const app = startChild(
    join(repoRoot, "apps/demo-next/node_modules/.bin/next"),
    ["dev", "--port", String(ports.app)],
    "demo-next.log",
    {
      ZITADEL_URL: env.ZITADEL_URL,
      ZITADEL_PROJECT_ID: state.projectId,
      ZITADEL_PROJECT_SECRET: env.ZITADEL_PROJECT_SECRET,
      NEXT_PUBLIC_ZITADEL_PROJECT_ID: state.projectId,
      DEMO_ACME_TEAM_ID: state.teamId,
      DEMO_ACME_CONNECTION_ID: state.connectionId,
    },
    join(repoRoot, "apps/demo-next"),
  );
  await waitFor(`${appUrl}/`, "demo-next", app);

  console.log(`
The demo is running. Open ${appUrl}/

  Acme's link:     ${appUrl}/login?team_id=${state.teamId}
  Public sign-in:  ${appUrl}/login

  Maya at "Acme Okta":  username ${MAYA.username}, password ${MAYA.password}

Logs are in ${stateDir}
To register Maya again, sign out and run: pnpm run demo:team-connections:reset
Press Ctrl+C to stop everything.
`);
}

// Creates the project, the Acme Team and the connection, and deploys the flows.
async function setUp(ports, appUrl, issuer) {
  log("creating the project");
  const project = cli([
    "project",
    "create",
    "--name",
    "acme-demo",
    "--origin",
    appUrl,
    "--server",
    "local",
  ]);
  log("creating the Team Acme");
  const team = cli(["team", "create", "--name", "Acme"]);

  log(`registering the connection ${SLUG}`);
  const flows = join(stateDir, ".zitadel/flows");
  cli(
    [
      "connection",
      "add",
      "oidc",
      "--slug",
      SLUG,
      "--display-name",
      "Acme Okta",
      "--issuer",
      issuer,
      "--client-id",
      MOCK_CLIENT.id,
    ],
    MOCK_CLIENT.secret,
  );
  // Stands in for a Team connection: `connection add` put the provider into
  // the default flow. Cut that flow down to sign-in through a provider only:
  // the Acme Team's flow offers Acme Okta, the default flow offers nothing.
  const written = JSON.parse(readFileSync(join(flows, "default-login.json"), "utf8"));
  // A provider sign-in that collides with an existing account returns to the entry step.
  const collision = { user_already_exists: { target: "identifier" } };
  const ssoOnly = (entry) => ({
    ...written,
    purposes: { login: "identifier" },
    steps: [
      {
        name: "identifier",
        fields: [],
        actions: [],
        ...entry,
        transitions: {
          sso_authenticated: { target: "done" },
          sso_user_not_found: { target: "register-sso" },
          ...collision,
        },
      },
      ...written.steps
        .filter((step) => step.name === "register-sso" || step.name === "done")
        .map((step) =>
          step.transitions ? { ...step, transitions: { ...step.transitions, ...collision } } : step,
        ),
    ],
  });
  const acmeFlow = {
    ...ssoOnly({ sso_providers: [SLUG] }),
    name: "acme-login",
    audience: { team_ids: [team.id] },
  };
  writeFileSync(join(flows, "acme-login.json"), `${JSON.stringify(acmeFlow, null, 2)}\n`);
  writeFileSync(join(flows, "default-login.json"), `${JSON.stringify(ssoOnly({}), null, 2)}\n`);

  log("deploying");
  cli(["deploy", "--message", "Acme Okta for the Acme Team"]);

  const { connections } = await api("POST", "/connections/query", {});
  const connectionId = connections.find((connection) => connection.slug === SLUG)?.id;
  if (!connectionId) {
    fail(`The server lists no connection ${SLUG} after the deploy.`);
  }
  const state = {
    version: STATE_VERSION,
    ports,
    projectId: project.project_id,
    teamId: team.id,
    connectionId,
  };
  writeFileSync(statePath, `${JSON.stringify(state, null, 2)}\n`);
  return state;
}

async function reset() {
  if (!existsSync(statePath)) {
    fail("Nothing to reset: the demo is not set up yet. Run: pnpm run demo:team-connections");
  }
  const users = cli(
    ["user", "list", "--all"],
    undefined,
    "Is the demo running? Start it first: pnpm run demo:team-connections",
  );
  const mayas = users.items.filter((user) => user.identifier === MAYA.email);
  for (const user of mayas) {
    cli(["user", "delete", user.id, "--force"]);
  }
  log(
    mayas.length > 0
      ? `deleted ${MAYA.email}. Her next sign-in through Acme's link registers her again.`
      : `${MAYA.email} is not registered. Nothing to do.`,
  );
}

function checkTools() {
  const wanted = readFileSync(join(repoRoot, ".nvmrc"), "utf8").trim();
  if (process.versions.node.split(".")[0] !== wanted) {
    fail(
      `This demo needs Node ${wanted} (from .nvmrc), and this is Node ${process.versions.node}. Run: nvm use`,
    );
  }
  if (spawnSync("go", ["version"]).status !== 0) {
    fail("This demo needs Go on PATH to build the server and the mock provider.");
  }
}

// Runs the CLI from source on the demo's folder and returns its JSON data.
function cli(args, input, hint) {
  const result = spawnSync(
    process.execPath,
    [cliBin, ...args, "--cwd", stateDir, "--non-interactive", "--json"],
    { cwd: repoRoot, input, encoding: "utf8", stdio: ["pipe", "pipe", "inherit"] },
  );
  if (result.status !== 0) {
    console.error(result.stdout);
    fail(`zitadel ${args.slice(0, 2).join(" ")} failed.${hint ? ` ${hint}` : ""}`);
  }
  return JSON.parse(result.stdout).data;
}

// The project's values `project create` wrote. The secret stays in this process and the app's server.
function projectEnv() {
  return parseEnv(readFileSync(join(stateDir, ".env.local"), "utf8"));
}

async function api(method, path, body) {
  const env = projectEnv();
  const response = await fetch(
    `${env.ZITADEL_URL}/api/v1/projects/${env.ZITADEL_PROJECT_ID}${path}`,
    {
      method,
      headers: {
        authorization: `Bearer ${env.ZITADEL_PROJECT_SECRET}`,
        "content-type": "application/json",
      },
      body: JSON.stringify(body),
    },
  );
  if (!response.ok) {
    fail(`${method} ${path} answered HTTP ${response.status}: ${await response.text()}`);
  }
  return response.json();
}

function run(command, args) {
  const result = spawnSync(command, args, { cwd: repoRoot, stdio: "inherit" });
  if (result.status !== 0) {
    fail(`${command} ${args.join(" ")} failed.`);
  }
}

function startChild(command, args, logName, env, cwd = repoRoot) {
  const out = openSync(join(stateDir, logName), "a");
  // Its own process group, so the shutdown stops the whole tree.
  const child = spawn(command, args, {
    cwd,
    env: { ...process.env, ...env },
    stdio: ["ignore", out, out],
    detached: true,
  });
  child.on("exit", (code) => {
    if (!stopping) {
      console.error(
        `[demo] ${logName} stopped with exit code ${code}. See ${join(stateDir, logName)}`,
      );
      shutdown(1);
    }
  });
  children.push(child);
  return child;
}

async function waitFor(url, what, child) {
  for (let i = 0; i < 360; i += 1) {
    if (child.exitCode !== null) {
      fail(`${what} stopped before it answered.`);
    }
    try {
      if ((await fetch(url)).status < 500) {
        return;
      }
    } catch {}
    await new Promise((resolve) => setTimeout(resolve, 500));
  }
  fail(`${what} did not answer at ${url} within 3 minutes.`);
}

// True when something answers on the port, on IPv4 or IPv6.
async function inUse(port) {
  const answers = (host) =>
    new Promise((resolve) => {
      const socket = connect({ port, host });
      socket.once("connect", () => {
        socket.destroy();
        resolve(true);
      });
      socket.once("error", () => resolve(false));
    });
  return (await answers("127.0.0.1")) || (await answers("::1"));
}

function shutdown(code) {
  if (stopping) {
    return;
  }
  stopping = true;
  for (const child of children) {
    try {
      process.kill(-child.pid, "SIGTERM");
    } catch {}
  }
  if (ownsServer) {
    log("stopping the local server");
    spawnSync(process.execPath, [cliBin, "stop", "--cwd", stateDir, "--non-interactive"], {
      stdio: "inherit",
    });
  }
  process.exit(code);
}

function fail(message) {
  console.error(`\n[demo] ${message}`);
  shutdown(1);
  process.exit(1);
}

function log(message) {
  console.log(`[demo] ${message}`);
}
