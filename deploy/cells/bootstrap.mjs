#!/usr/bin/env node
// The cells prototype's bootstrap (README.md, "Run the prototype locally"):
// what an operator does by hand before a deployment with cells serves, done
// by the Compose stack's one-shot services, each step a no-op when done.
//
//   node deploy/cells/bootstrap.mjs root     mint the root account's password and
//                                            the document the platform imports
//   node deploy/cells/bootstrap.mjs enroll   add the cell us1 and hand its join
//                                            token to us1 in the state directory
//   node deploy/cells/bootstrap.mjs setup    once us1 has joined: give the root's
//                                            team the default residency us1, mint
//                                            a personal access token, say what next
//
// enroll and setup sign the root in as the console does: the platform's login
// flow with the publishable key from /console/runtime.json, then the handoff
// exchange for a session cookie, which adding a cell needs (ADR 098). Node
// 24 and this checkout's packages/config/bootstrap-user.mjs, nothing else.
//
// Environment (the Compose file sets the in-network values):
//   CELLS_URL          where the script calls, the router (http://localhost:8080)
//   CELLS_ORIGIN       the deployment's public origin (CELLS_URL): the Origin of the
//                      login flow's calls, whose publishable key is held to it
//   CELLS_STATE_DIR    where the root's login, its document, us1's join token and
//                      the personal access token are kept (required)
//   CELLS_STATE_OWNER  uid:gid the files are handed to, for the servers to read
//   CELLS_ROOT_EMAIL   the root's email (root@example.com)
//   CELLS_ROOT_PASSWORD the root's password on the first run (a random one)
import { randomBytes } from "node:crypto";
import {
  chownSync,
  existsSync,
  mkdirSync,
  readFileSync,
  realpathSync,
  writeFileSync,
} from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

import { bootstrapUserDocument } from "../../packages/config/bootstrap-user.mjs";

const ROOT_USER_ID = "user_root";
const PLATFORM_PROJECT_ID = "proj_platform";
// The server's default user schema, which its seed publishes: a document
// naming a schema the server lacks imports a user who can never sign in.
const ROOT_SCHEMA_URL = "https://zitadel.com/schemas/v1/default-human-user.json";
const CELL = { id: "us1", jurisdiction: "us" };
// What the root's personal access token may do: the scopes a person's token
// can carry (the MCP endpoint's scopes_supported) but minting another.
const PAT_DAYS = 30;

const url = (process.env.CELLS_URL || "http://localhost:8080").replace(/\/+$/, "");
const origin = (process.env.CELLS_ORIGIN || url).replace(/\/+$/, "");
const stateDir = process.env.CELLS_STATE_DIR ?? "";
const owner = process.env.CELLS_STATE_OWNER;
const files = {
  login: join(stateDir, "root.json"),
  document: join(stateDir, "root-user.json"),
  joinToken: join(stateDir, `${CELL.id}.join-token`),
  pat: join(stateDir, "root.pat"),
};

// Run as a script, a step; imported (e2e/cells), only signIn.
if (process.argv[1] && import.meta.url === pathToFileURL(realpathSync(process.argv[1])).href) {
  const steps = { root, enroll, setup };
  const step = process.argv[2];
  if (!stateDir) {
    console.error("bootstrap: set CELLS_STATE_DIR, the directory the steps share");
    process.exit(64);
  }
  if (!steps[step]) {
    console.error(`usage: bootstrap.mjs ${Object.keys(steps).join("|")}`);
    process.exit(64);
  }
  try {
    await steps[step]();
  } catch (error) {
    console.error(`bootstrap ${step}: ${error instanceof Error ? error.message : String(error)}`);
    process.exit(1);
  }
}

/** Mints the root account once: its login, and the document the platform imports at seed. */
async function root() {
  mkdirSync(stateDir, { recursive: true, mode: 0o755 });
  if (existsSync(files.login) && existsSync(files.document)) {
    console.log(`root: ${readLogin().email} exists (${files.login})`);
    return;
  }
  const login = {
    email: process.env.CELLS_ROOT_EMAIL || "root@example.com",
    password: process.env.CELLS_ROOT_PASSWORD || randomBytes(18).toString("base64url"),
    user_id: ROOT_USER_ID,
  };
  const document = bootstrapUserDocument({
    ...login,
    project_id: PLATFORM_PROJECT_ID,
    schema_url: ROOT_SCHEMA_URL,
  });
  write(files.login, `${JSON.stringify(login, null, 2)}\n`, 0o600);
  write(files.document, `${JSON.stringify(document, null, 2)}\n`);
  console.log(`root: minted ${login.email} (${login.user_id})`);
}

/** Adds us1 on the platform and leaves its join token where us1 reads it at start. */
async function enroll() {
  const session = await signIn();
  const { cells } = await session.call("GET", "/api/v1/platform/cells");
  const known = cells.find((c) => c.id === CELL.id);
  if (known?.state === "active") {
    console.log(`enroll: ${CELL.id} has joined the platform`);
    return;
  }
  if (known) {
    if (existsSync(files.joinToken)) {
      console.log(`enroll: ${CELL.id} is added; its join token is in ${files.joinToken}`);
      return;
    }
    throw new Error(
      `${CELL.id} is added but has not joined, and its one-time join token is gone: start the stack over (docker compose down -v, then rm -rf deploy/cells/.data)`,
    );
  }
  const created = await session.call("POST", "/api/v1/platform/cells", {
    id: CELL.id,
    jurisdiction: CELL.jurisdiction,
    url: origin,
  });
  write(files.joinToken, created.join_token, 0o600);
  console.log(
    `enroll: added ${CELL.id} (${CELL.jurisdiction}); its join token, valid until ${created.join_token_expires_at}, is in ${files.joinToken}`,
  );
}

/** Once us1 has joined: the root's team creates in us1, a PAT, and the next steps. */
async function setup() {
  const session = await signIn();
  const residencies = await waitForResidency(CELL.id);

  const { teams } = await session.call("GET", "/api/v1/platform/users/me/teams");
  const personal = teams.find((t) => t.personal) ?? teams[0];
  if (!personal) {
    throw new Error("the root has no team: the platform's seed should have made its personal team");
  }
  const team = await session.call("GET", `/api/v1/platform/teams/${personal.id}`);
  if (team.default_residency !== CELL.id) {
    await session.call("PATCH", `/api/v1/platform/teams/${personal.id}`, {
      default_residency: CELL.id,
    });
  }

  let pat = existsSync(files.pat) ? readFileSync(files.pat, "utf8").trim() : "";
  if (pat && (await statusOf(pat)) !== 200) {
    pat = "";
  }
  if (!pat) {
    const metadata = await call("GET", "/.well-known/oauth-protected-resource/api/v1/mcp");
    const created = await session.call("POST", "/api/v1/platform/users/me/personal_access_tokens", {
      name: "cells bootstrap",
      scopes: metadata.scopes_supported.filter((s) => s !== "personal_access_token.create"),
      expires_at: new Date(Date.now() + PAT_DAYS * 24 * 3600 * 1000).toISOString(),
    });
    pat = created.token;
    write(files.pat, `${pat}\n`, 0o600);
  }

  const login = readLogin();
  const cells = residencies
    .map((r) => `${r.id} (${r.jurisdiction}${r.default ? ", the default" : ""})`)
    .join(", ");
  console.log(`
The cells prototype serves at ${origin}: the platform with eu1, and us1.

  Cells:     ${cells}
  Console:   ${origin}/console/   ${login.email} / ${login.password}
  Root team: ${personal.id}, default residency ${CELL.id}
  Root PAT:  ${pat}

With the CLI (pnpm run cli -- … from this checkout), each in a folder of its own:
  zitadel login --server ${origin}
  zitadel project create --server ${origin} --residency ${CELL.id} --name demo --origin http://localhost:3000
  ZITADEL_TOKEN=${pat} zitadel project create --server ${origin} --residency eu1 --name demo --origin http://localhost:3000
  ZITADEL_TOKEN=${pat} zitadel platform cell list --server ${origin}

With curl, through the router:
  curl -s ${origin}/api/v1/platform/residencies
  curl -s -X POST ${origin}/api/v1/projects -H 'X-Client-Region: us' -H 'content-type: application/json' -d '{"name":"in us1"}'
  curl -s -X POST ${origin}/api/v1/projects -H 'content-type: application/json' -d '{"name":"in eu1"}'

Print this again: docker compose -f deploy/cells/docker-compose.yaml run --rm bootstrap`);
}

/** Waits for the cell to be one a project can be created in, and answers the list. */
async function waitForResidency(id, seconds = 60) {
  const deadline = Date.now() + seconds * 1000;
  for (;;) {
    const { residencies } = await call("GET", "/api/v1/platform/residencies");
    if (residencies.some((r) => r.id === id)) {
      return residencies;
    }
    if (Date.now() > deadline) {
      throw new Error(`${id} has not joined the platform within ${seconds}s: see its log`);
    }
    await new Promise((resolve) => setTimeout(resolve, 1000));
  }
}

/**
 * Signs a person of the platform in as the console's login widget does, the
 * root by default, at `at` (CELLS_URL) for the origin `from` (CELLS_ORIGIN),
 * and answers their session: its token, the CSRF token of its writes, and
 * `call`, which sends both. e2e/cells signs its people in with it.
 *
 * @param {{ email: string, password: string }} [login]
 * @param {{ url?: string, origin?: string }} [where]
 */
export async function signIn(login = readLogin(), { url: at = url, origin: from = origin } = {}) {
  const call = (method, path, body, headers) => callAt(at, method, path, body, headers);
  const runtime = await call("GET", "/console/runtime.json");
  if (runtime.platform_project_id !== PLATFORM_PROJECT_ID || !runtime.publishable_key) {
    throw new Error(`${at}/console/runtime.json names no platform project: is this the platform?`);
  }
  // The publishable key is held to the console's origin. Only these calls
  // claim it: a cookie's write from an Origin that is not the Host it is sent
  // to, as from inside the Compose network, fails the CSRF origin check.
  const key = { authorization: `Bearer ${runtime.publishable_key}`, origin: from };
  const values = { email: login.email, password: login.password };
  // The flow keeps its state in a sealed _zflow_<id> cookie, re-set by every answer.
  let flowCookie = "";
  const flow = async (path, body) => {
    const response = await requestAt(at, "POST", path, body, {
      ...key,
      ...(flowCookie ? { cookie: flowCookie } : {}),
    });
    for (const raw of response.headers.getSetCookie()) {
      const [pair] = raw.split(";", 1);
      if (pair.startsWith("_zflow_") && !pair.endsWith("=")) {
        flowCookie = pair;
      }
    }
    return answer(response, `POST ${path}`);
  };
  let step = await flow("/api/v1/platform/flows", { purpose: "login" });
  for (let hop = 0; !step.handoff_token; hop += 1) {
    if (hop === 6) {
      throw new Error(`the login flow did not finish (last step: ${step.step?.name})`);
    }
    const fields = {};
    for (const field of step.step?.fields ?? []) {
      const value = values[field.name.split(/[#/.]/).at(-1).toLowerCase()];
      if (value === undefined) {
        throw new Error(`the login flow asks for ${field.name}, which ${login.email} has not`);
      }
      fields[field.name] = value;
    }
    step = await flow(`/api/v1/platform/flows/${step.id}/submit`, { action: "submit", fields });
  }
  const exchanged = await call(
    "POST",
    "/api/v1/platform/sessions/exchange",
    { handoff_token: step.handoff_token },
    key,
  );
  const cookie = { cookie: `__Host-zitadel_session=${exchanged.session_token}` };
  const { csrf_token } = await call("GET", "/api/v1/platform/sessions/me/csrf", undefined, cookie);
  return {
    token: exchanged.session_token,
    csrf: csrf_token,
    call: (method, path, body) =>
      call(method, path, body, {
        ...cookie,
        ...(method === "GET" ? {} : { "x-zitadel-csrf": csrf_token }),
      }),
  };
}

async function statusOf(bearer) {
  const response = await request("GET", "/api/v1/platform/users/me", undefined, {
    authorization: `Bearer ${bearer}`,
  });
  return response.status;
}

async function call(method, path, body, headers = {}) {
  return callAt(url, method, path, body, headers);
}

async function request(method, path, body, headers = {}) {
  return requestAt(url, method, path, body, headers);
}

async function callAt(at, method, path, body, headers = {}) {
  return answer(await requestAt(at, method, path, body, headers), `${method} ${path}`);
}

async function requestAt(at, method, path, body, headers = {}) {
  return fetch(`${at}${path}`, {
    method,
    headers: {
      ...(body === undefined ? {} : { "content-type": "application/json" }),
      ...headers,
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
}

async function answer(response, what) {
  const text = await response.text();
  if (!response.ok) {
    throw new Error(`${what} answered ${response.status}: ${text}`);
  }
  return text ? JSON.parse(text) : {};
}

function readLogin() {
  if (!existsSync(files.login)) {
    throw new Error(`${files.login} is missing: run the root step first`);
  }
  return JSON.parse(readFileSync(files.login, "utf8"));
}

function write(path, content, mode = 0o644) {
  writeFileSync(path, content, { mode });
  if (owner) {
    const [uid, gid] = owner.split(":").map(Number);
    chownSync(path, uid, gid ?? uid);
  }
}
