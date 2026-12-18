import { request as httpRequest } from "node:http";

import {
  DEFAULT_FLOW_SCHEMA_URI,
  getDefaultHumanUserSchemaBody,
  getDefaultLoginFlow,
} from "@zitadel/config/defaults";

import { stack } from "./stack";

/** The server's session cookie under its canonical name (ADR 083). */
const SESSION_COOKIE = "__Host-zitadel_session";

/** One answer of the API, with what a failing assertion should print. */
export interface Answer {
  status: number;
  // biome-ignore lint/suspicious/noExplicitAny: a JSON body, read by the assertions.
  body: any;
  headers: Headers;
  /** `METHOD url → status body`, for assertion messages. */
  describe: string;
}

export interface CallOptions {
  /** `Authorization: Bearer`: a PAT, a project secret. */
  bearer?: string;
  /** A session: sent as the session cookie, with its CSRF token on a write. */
  session?: { token: string; csrf?: string };
  body?: unknown;
  headers?: Record<string, string>;
}

/**
 * Calls `base` + `path`, and answers the status, the parsed body and the
 * headers. Over node:http rather than fetch: fetch resends a request that
 * got 421 once on a new connection (WHATWG fetch, "HTTP-network-or-cache
 * fetch"), and Node's sometimes fails that resend of a body with
 * RequestContentLengthMismatchError, where these tests want the 421 itself.
 */
export async function call(
  base: string,
  method: string,
  path: string,
  options: CallOptions = {},
): Promise<Answer> {
  const { bearer, session, body, headers = {} } = options;
  const url = `${base}${path}`;
  const payload = body === undefined ? undefined : Buffer.from(JSON.stringify(body));
  const response = await new Promise<{ status: number; headers: Headers; text: string }>(
    (resolve, reject) => {
      const req = httpRequest(
        url,
        {
          method,
          timeout: 15_000,
          headers: {
            ...(payload ? { "content-type": "application/json" } : {}),
            ...(bearer ? { authorization: `Bearer ${bearer}` } : {}),
            ...(session ? { cookie: `${SESSION_COOKIE}=${session.token}` } : {}),
            ...(session?.csrf && method !== "GET" ? { "x-zitadel-csrf": session.csrf } : {}),
            ...headers,
          },
        },
        (res) => {
          const chunks: Buffer[] = [];
          res.on("data", (chunk: Buffer) => chunks.push(chunk));
          res.on("error", reject);
          res.on("end", () => {
            const answered = new Headers();
            for (const [name, value] of Object.entries(res.headers)) {
              for (const one of Array.isArray(value) ? value : [value ?? ""]) {
                answered.append(name, one);
              }
            }
            resolve({
              status: res.statusCode ?? 0,
              headers: answered,
              text: Buffer.concat(chunks).toString("utf8"),
            });
          });
        },
      );
      req.on("timeout", () => req.destroy(new Error(`${method} ${url}: no answer within 15s`)));
      req.on("error", reject);
      req.end(payload);
    },
  );
  let parsed: unknown = response.text;
  try {
    parsed = response.text ? JSON.parse(response.text) : undefined;
  } catch {
    // Not JSON (the router's own 502, an HTML page): kept as text.
  }
  return {
    status: response.status,
    body: parsed,
    headers: response.headers,
    describe: `${method} ${url} → ${response.status} ${response.text.slice(0, 600)}`,
  };
}

/** Throws unless the answer has `status`, naming the call. */
export function expectStatus(answer: Answer, status: number): Answer {
  if (answer.status !== status) {
    throw new Error(`expected ${status}: ${answer.describe}`);
  }
  return answer;
}

/** The cell a `421 cell.misdirected` names, `{ served_by, cell_id }`. */
export function misdirectedTo(answer: Answer): Record<string, string> | undefined {
  return answer.body?.details?.details;
}

/**
 * Calls `attempt` every `intervalMs` until `done` holds for its result, and
 * answers that result and how long it took; fails after `timeoutMs` with the
 * last result.
 */
export async function poll<T extends { describe: string }>(
  what: string,
  attempt: () => Promise<T>,
  done: (value: T) => boolean,
  { timeoutMs = 20_000, intervalMs = 200 } = {},
): Promise<{ value: T; elapsedMs: number }> {
  const start = Date.now();
  for (;;) {
    const value = await attempt();
    const elapsedMs = Date.now() - start;
    if (done(value)) {
      return { value, elapsedMs };
    }
    if (elapsedMs > timeoutMs) {
      throw new Error(`${what}: not within ${timeoutMs / 1000}s; last ${value.describe}`);
    }
    await new Promise((resolve) => setTimeout(resolve, intervalMs));
  }
}

/** A person of the platform, signed in through the router as the console signs in. */
export interface Person {
  email: string;
  token: string;
  csrf: string;
}

/**
 * Signs a person in to the platform as the console does: the login flow with
 * the console's publishable key and the router's Origin, the handoff
 * exchange for a session, then the session's CSRF token.
 */
export async function signInPerson(login: { email: string; password: string }): Promise<Person> {
  const runtime = expectStatus(await call(stack.router, "GET", "/console/runtime.json"), 200).body;
  if (runtime?.platform_project_id !== "proj_platform" || !runtime?.publishable_key) {
    throw new Error(`${stack.router}/console/runtime.json names no platform project`);
  }
  const key = { authorization: `Bearer ${runtime.publishable_key}`, origin: stack.router };
  const handoff = await runLoginFlow("/api/v1/platform/flows", key, login, {
    who: login.email,
    sendSessionToken: false,
  });
  const exchanged = expectStatus(
    await call(stack.router, "POST", "/api/v1/platform/sessions/exchange", {
      headers: key,
      body: { handoff_token: handoff },
    }),
    200,
  );
  const token: string = exchanged.body.session_token;
  const csrf = expectStatus(
    await call(stack.router, "GET", "/api/v1/platform/sessions/me/csrf", { session: { token } }),
    200,
  );
  return { email: login.email, token, csrf: csrf.body.csrf_token };
}

/**
 * Runs a login flow at `flows` through the router as `<zitadel-login>` does,
 * submitting `values` for the fields each step asks for, and answers the
 * handoff token. The flow keeps its state in a sealed `_zflow_<id>` cookie,
 * re-set by every answer. `headers` carry the flow's credential and Origin.
 */
async function runLoginFlow(
  flows: string,
  headers: Record<string, string>,
  login: { email: string; password: string },
  { who, sendSessionToken }: { who: string; sendSessionToken: boolean },
): Promise<string> {
  let flowCookie = "";
  const flow = async (path: string, body: unknown) => {
    const response = await fetch(`${stack.router}${path}`, {
      method: "POST",
      signal: AbortSignal.timeout(15_000),
      headers: {
        "content-type": "application/json",
        ...headers,
        ...(flowCookie ? { cookie: flowCookie } : {}),
      },
      body: JSON.stringify(body),
    });
    for (const raw of response.headers.getSetCookie()) {
      const [pair = ""] = raw.split(";", 1);
      if (pair.startsWith("_zflow_") && !pair.endsWith("=")) {
        flowCookie = pair;
      }
    }
    const text = await response.text();
    if (!response.ok) {
      throw new Error(`POST ${path} → ${response.status} ${text}`);
    }
    return JSON.parse(text);
  };
  const values: Record<string, string> = { email: login.email, password: login.password };
  let step = await flow(flows, { purpose: "login" });
  for (let hop = 0; !step.handoff_token; hop += 1) {
    if (hop === 6) {
      throw new Error(`${who}'s login flow did not finish (last step: ${step.step?.name})`);
    }
    const fields: Record<string, string> = {};
    for (const field of (step.step?.fields ?? []) as { name: string }[]) {
      const value = values[field.name.split(/[#/.]/).at(-1)?.toLowerCase() ?? ""];
      if (value === undefined) {
        throw new Error(`${who}'s login flow asks for ${field.name}`);
      }
      fields[field.name] = value;
    }
    step = await flow(`${flows}/${step.id}/submit`, {
      ...(sendSessionToken ? { session_token: step.session_token } : {}),
      action: "submit",
      fields,
    });
  }
  return step.handoff_token;
}

/** A unique name for what a test creates. */
export function unique(prefix: string): string {
  return `${prefix} ${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;
}

/**
 * A project's end user who can sign in at the project's hosted login: the
 * project gets the default schema and login flow released and deployed to
 * its primary origin, as the test kit's `bootstrapProject` does, and a user
 * with a password. Everything goes through the router with the project
 * secret, so it reaches the project's own cell only.
 */
export async function deployLoginWithUser(
  projectId: string,
  projectSecret: string,
): Promise<{ email: string; password: string }> {
  const at = `/api/v1/projects/${projectId}`;
  const send = async (method: string, path: string, body?: unknown) =>
    call(stack.router, method, `${at}${path}`, { bearer: projectSecret, body });
  const schema = expectStatus(
    await send("POST", "/schemas", getDefaultHumanUserSchemaBody({})),
    201,
  );
  const flow = expectStatus(
    await send("POST", "/flow_definitions", {
      schema_uri: DEFAULT_FLOW_SCHEMA_URI,
      flow_definition: getDefaultLoginFlow({}),
    }),
    201,
  );
  const release = expectStatus(
    await send("POST", "/releases", {
      pointers: [
        { kind: "schema", revision_id: schema.body.id },
        { kind: "flow_definition", revision_id: flow.body.id },
      ],
    }),
    201,
  );
  expectStatus(
    await send("POST", "/deployments", { release_id: release.body.id, targets: "primary" }),
    201,
  );
  const email = `${unique("end").replace(" ", "-")}@example.com`;
  const password = `Pw!${crypto.randomUUID()}`;
  const user = expectStatus(
    await send("POST", "/users", { schema: schema.body.id, attributes: { email } }),
    201,
  );
  expectStatus(await send("PUT", `/users/${user.body.id}/password`, { password }), 204);
  return { email, password };
}

/** The origin every project created here lists as its primary one. */
export const APP_ORIGIN = "http://localhost:3000";

/**
 * Signs a project's end user in at the project's hosted login API, as
 * `<zitadel-login>` does: the login flow with the project secret and the
 * app's Origin, then the handoff exchange for a session. Answers the
 * session's token.
 */
export async function signInEndUser(
  projectId: string,
  projectSecret: string,
  user: { email: string; password: string },
): Promise<string> {
  const handoff = await runLoginFlow(
    `/api/v1/projects/${projectId}/flows`,
    { authorization: `Bearer ${projectSecret}`, origin: APP_ORIGIN },
    user,
    { who: "the end user", sendSessionToken: true },
  );
  const exchanged = expectStatus(
    await call(stack.router, "POST", `/api/v1/projects/${projectId}/sessions/exchange`, {
      bearer: projectSecret,
      body: { handoff_token: handoff },
    }),
    200,
  );
  return exchanged.body.session_token;
}
