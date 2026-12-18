/**
 * Demo of the integrity proof of concept: boots a local server, creates a
 * project with the fixture's two primary origins, and runs the cases of the
 * branch it is on, printing each request, status and response.
 *
 * Run it with `turbo run example:integrity --filter=@zitadel/testing`.
 */
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

import { runCli } from "../../src/cli";
import { bootLocalServer } from "../../src/lifecycle";
import { cases } from "./cases";

export const MAIN_ORIGIN = "http://main.localhost:3000";
export const BACKOFFICE_ORIGIN = "http://backoffice.localhost:3000";

const FIXTURE = fileURLToPath(new URL("./base/.zitadel", import.meta.url));

/** One rule the live configuration breaks, as the server names it. */
export interface Failure {
  resource: string;
  rule: string;
  field?: string;
  message: string;
}

export interface Answer {
  status: number;
  // biome-ignore lint/suspicious/noExplicitAny: the demo prints whatever the server answers.
  body: any;
  /** What an accepted save warns about: the apply answer's, or a single save's header. */
  warnings: Failure[];
}

export interface Demo {
  projectId: string;
  /** Sends one request to the project and prints it with its answer. */
  call(
    method: string,
    path: string,
    body?: unknown,
    headers?: Record<string, string>,
  ): Promise<Answer>;
  /** Runs the CLI against the project, in a folder, and prints what it wrote. */
  cli(args: string[], folder?: string): Promise<{ exitCode: number; output: string }>;
  /** The fixture's folder, the one that holds `.zitadel/`. */
  fixture: string;
  /** Prints the heading of a case. */
  step(title: string): void;
  /** Records whether a case met its expectation. */
  expect(name: string, met: boolean, got: string): void;
  /** A document of the fixture, without its `$schema`. */
  // biome-ignore lint/suspicious/noExplicitAny: fixture documents are edited freely by the cases.
  document(kind: "schemas" | "flows" | "connections" | "policies", name: string): any;
  /** The whole fixture as a configuration bundle. */
  bundle(): Record<string, unknown>;
}

function read(kind: string, file: string): Record<string, unknown> {
  const { $schema: _, ...document } = JSON.parse(readFileSync(join(FIXTURE, kind, file), "utf8"));
  return document;
}

function all(kind: string): Record<string, unknown>[] {
  return readdirSync(join(FIXTURE, kind))
    .filter((file) => file.endsWith(".json"))
    .sort()
    .map((file) => read(kind, file));
}

async function main(): Promise<void> {
  const server = await bootLocalServer({ serverBinary: process.env.ZITADEL_SERVER_BINARY });
  const results: Array<{ name: string; met: boolean; got: string }> = [];
  try {
    const request = async (
      token: string | undefined,
      method: string,
      url: string,
      body?: unknown,
      headers: Record<string, string> = {},
    ): Promise<Answer> => {
      const response = await fetch(`${server.baseUrl}${url}`, {
        method,
        headers: {
          ...(body === undefined ? {} : { "content-type": "application/json" }),
          ...(token === undefined ? {} : { authorization: `Bearer ${token}` }),
          ...headers,
        },
        body: body === undefined ? undefined : JSON.stringify(body),
      });
      const text = await response.text();
      const parsed = text === "" ? undefined : JSON.parse(text);
      const header = response.headers.get("zitadel-warnings");
      const answer: Answer = {
        status: response.status,
        body: parsed,
        warnings: header === null ? (parsed?.warnings ?? []) : JSON.parse(header),
      };
      console.log(`\n> ${method} ${url}`);
      if (body !== undefined) {
        console.log(indent(JSON.stringify(body, null, 2), "> "));
      }
      console.log(`< ${answer.status}`);
      const version = response.headers.get("zitadel-version");
      if (version !== null) {
        console.log(`< zitadel-version: ${version}`);
      }
      if (header !== null) {
        console.log(`< zitadel-warnings: ${header}`);
      }
      if (answer.body !== undefined) {
        console.log(indent(JSON.stringify(redact(answer.body), null, 2), "< "));
      }
      return answer;
    };

    console.log("# Setup");
    const created = await request(undefined, "POST", "/projects", {
      name: "integrity-demo",
      origins: [MAIN_ORIGIN, BACKOFFICE_ORIGIN].map((pattern) => ({ pattern, kind: "primary" })),
      seed_defaults: false,
    });
    const projectId: string = created.body.id;
    const secret: string = created.body.project_secret;
    const demo: Demo = {
      projectId,
      call: (method, path, body, headers) =>
        request(secret, method, `/projects/${projectId}${path}`, body, headers),
      fixture: join(FIXTURE, ".."),
      cli: async (args, folder = join(FIXTURE, "..")) => {
        const result = await runCli({
          args: [...args, "-c", folder],
          env: {
            ZITADEL_URL: server.baseUrl,
            ZITADEL_PROJECT_ID: projectId,
            ZITADEL_PROJECT_SECRET: secret,
            ZITADEL_TELEMETRY_DISABLED: "1",
            NO_COLOR: "1",
          },
        });
        const output = `${result.stdout}${result.stderr}`.trim();
        console.log(`\n$ zitadel ${args.join(" ")}`);
        console.log(indent(output, "  "));
        console.log(`  (exit ${result.exitCode})`);
        return { exitCode: result.exitCode, output };
      },
      step: (title) => console.log(`\n# ${title}`),
      expect: (name, met, got) => {
        results.push({ name, met, got });
        console.log(`= ${met ? "PASS" : "FAIL"} ${name}: ${got}`);
      },
      document: (kind, name) => read(kind, `${name}.json`),
      bundle: () => ({
        schemas: all("schemas"),
        flow_definitions: all("flows"),
        connections: all("connections"),
        policies: all("policies"),
      }),
    };
    await demo.call("PATCH", "/variables", {
      GOOGLE_CLIENT_ID: "demo-client-id",
      GOOGLE_CLIENT_SECRET: { value: "demo-client-secret", secret: true },
    });
    await cases(demo);
  } finally {
    await server.stop();
  }

  console.log("\n# Summary");
  for (const result of results) {
    console.log(`${result.met ? "PASS" : "FAIL"}  ${result.name}  (${result.got})`);
  }
  if (results.some((result) => !result.met)) {
    process.exitCode = 1;
  }
}

function indent(text: string, prefix: string): string {
  return text
    .split("\n")
    .map((line) => prefix + line)
    .join("\n");
}

/** Keeps secrets out of the printed answers. */
function redact(body: unknown): unknown {
  if (Array.isArray(body)) {
    return body.map(redact);
  }
  if (body !== null && typeof body === "object") {
    return Object.fromEntries(
      Object.entries(body).map(([key, value]) => [
        key,
        /secret|token/.test(key) && typeof value === "string" ? "<redacted>" : redact(value),
      ]),
    );
  }
  return body;
}

await main();
