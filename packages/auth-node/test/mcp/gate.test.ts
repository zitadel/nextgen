import { readFileSync } from "node:fs";
import { createMcpHandler, McpServer, ResourceTemplate } from "@modelcontextprotocol/server";
import { z } from "zod";

import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelAuthError } from "../../src/failure/failure.ts";
import { coaz, type ZitadelCoazEvaluator } from "../../src/authzen/authzen.ts";
import { ZitadelAudience, ZitadelResourceUrl } from "../../src/identifier/identifiers.ts";
import { caller, rule } from "../../src/mcp/access.ts";
import { parseStrict, ZitadelMcpGate, type ZitadelMcpGateOptions } from "../../src/mcp/gate.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/testkit.ts";

const url = "https://mcp.example.com/mcp";
const roles = { "urn:zitadel:iam:org:project:roles": { admin: { t: "x" } } };

function server(): McpServer {
  const made = new McpServer({ name: "todos", version: "1" });
  const reply = (text: string) => ({ content: [{ type: "text" as const, text }] });
  const tool = (name: string, meta?: Record<string, unknown>) =>
    made.registerTool(
      name,
      { inputSchema: z.object({ team_id: z.string().optional() }), ...(meta && { _meta: meta }) },
      async (_input, context) => reply(`${name} by ${caller(context)?.id ?? "nobody"}`),
    );
  tool("open", rule({ public: true }));
  tool("plain");
  tool("admin", rule({ roles: ["admin"] }));
  tool("scoped", rule({ scopes: ["todos:delete"] }));
  tool("own_team", rule({ team: { argument: "team_id" } }));
  tool("strong", rule({ login: { mfa: true } }));
  tool("policy", { "net.openid.authzen/coaz-mcp": {} });
  tool(
    "refund",
    coaz({
      evaluations: [{ action: { name: "refund" } }, { action: { name: "audit" } }],
      resource: { type: "invoice", id: "$params.arguments.team_id" },
      context: { by: { agent: "$token.?missing", sub: "$token.sub" } },
    }),
  );
  made.registerResource(
    "any",
    new ResourceTemplate("todo://{id}", { list: undefined }),
    {},
    async () => ({ contents: [] }),
  );
  tool("broken", { "com.zitadel/access": { nonsense: true } });
  made.registerResource(
    "archive",
    "todo://archive",
    { _meta: rule({ roles: ["admin"] }) },
    async () => ({
      contents: [{ uri: "todo://archive", text: "a" }],
    }),
  );
  return made;
}

async function setup(options: Partial<ZitadelMcpGateOptions> = {}) {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
  const gate = new ZitadelMcpGate(auth, createMcpHandler(server), {
    resourceUrl: ZitadelResourceUrl.from(url),
    audiences: [ZitadelAudience.from(issuer.clientId)],
    ...options,
  });
  const send = async (
    body: unknown,
    claims?: Record<string, unknown>,
    headers: Record<string, string> = {},
  ) =>
    gate.fetch(
      new Request(url, {
        method: "POST",
        headers: {
          "content-type": "application/json",
          accept: "application/json, text/event-stream",
          ...(claims && { authorization: `Bearer ${await issuer.token(claims)}` }),
          ...headers,
        },
        body: typeof body === "string" ? body : JSON.stringify(body),
      }),
    );
  const message = (method: string, params: object = {}) => ({
    jsonrpc: "2.0",
    id: 1,
    method,
    params,
  });
  const call = (name: string, claims?: Record<string, unknown>, args: object = {}) =>
    send(message("tools/call", { name, arguments: args }), claims);
  return { issuer, gate, send, call, message };
}

describe("parseStrict", () => {
  it.each([
    '{"a":1,"a":2}',
    '{"method":"x","Method":"y"}',
    '{"params":{"NAME":"x"}}',
    `${"[".repeat(65)}${"]".repeat(65)}`,
    "{",
  ])("refuses %s", (text) => {
    expect(() => parseStrict(text)).toThrow();
  });

  it("keeps the case of tool arguments", () => {
    expect(parseStrict('{"params":{"arguments":{"Name":"a","name":"b"}}}')).toBeDefined();
  });
});

describe("ZitadelMcpGate", () => {
  it.each([
    ["resourceUrl", { resourceUrl: "http://mcp.example.com" as never }],
    ["metadataUrl", { metadataUrl: "https://other.example/x" }],
    ["bodyLimit", { bodyLimit: 1 }],
    ["callers", { callers: [] }],
  ])("refuses to start with a wrong %s", async (field, options) => {
    await expect(setup(options)).rejects.toThrow(`config_invalid (${field})`);
  });

  it("serves its metadata with the scopes of the rules", async () => {
    const { gate } = await setup();
    const response = await gate.fetch(
      new Request("https://mcp.example.com/.well-known/oauth-protected-resource/mcp"),
    );
    await expect(response.json()).resolves.toMatchObject({
      resource: url,
      scopes_supported: ["todos:delete"],
    });
  });

  it("lets anybody list and call public tools", async () => {
    const { send, call, message } = await setup();
    expect((await send(message("tools/list"))).status).toBe(200);
    await expect((await call("open")).text()).resolves.toContain("open by nobody");
  });

  it("gives the tool its caller", async () => {
    const { call } = await setup();
    await expect((await call("plain", {})).text()).resolves.toContain("plain by user-1");
  });

  it.each([
    ["plain", undefined, {}, 401],
    ["unknown", undefined, {}, 401],
    ["unknown", {}, {}, 403],
    ["admin", {}, {}, 403],
    ["admin", { ...roles, "urn:zitadel:iam:user:resourceowner:id": "t" }, {}, 200],
    ["scoped", {}, {}, 403],
    ["scoped", { scope: "todos:delete" }, {}, 200],
    ["own_team", { "urn:zitadel:iam:user:resourceowner:id": "t" }, { team_id: "other" }, 403],
    ["own_team", { "urn:zitadel:iam:user:resourceowner:id": "t" }, { team_id: "t" }, 200],
    ["strong", {}, {}, 401],
    ["strong", { amr: ["mfa"] }, {}, 200],
    ["broken", {}, {}, 500],
    // Without `coaz` the mapping is ignored.
    ["policy", {}, {}, 200],
    ["plain", { sub: "s", client_id: "s", sid: undefined, auth_time: undefined }, {}, 403],
    ["plain", { aud: "other" }, {}, 401],
  ])("answers %s with %j and %j by %s", async (name, claims, args, status) => {
    const { call } = await setup();
    expect((await call(name, claims, args)).status).toBe(status);
  });

  it("names the missing scope and the needed login in the challenge", async () => {
    const { call } = await setup();
    expect((await call("scoped")).headers.get("www-authenticate")).toContain(
      'scope="todos:delete"',
    );
    expect((await call("strong", {})).headers.get("www-authenticate")).toContain(
      'error="insufficient_user_authentication", acr_values="mfa"',
    );
    expect((await call("admin", {})).headers.get("www-authenticate")).toBeNull();
  });

  it.each([
    ["plain", undefined, 401],
    ["scoped", {}, 403],
    ["plain", { aud: "other" }, 401],
  ])("refuses %s with %j by an empty body", async (name, claims, status) => {
    const { call } = await setup();
    const response = await call(name, claims);
    expect(response.status).toBe(status);
    await expect(response.text()).resolves.toBe("");
  });

  it("applies the rule of a resource", async () => {
    const { send, message } = await setup();
    const response = await send(message("resources/read", { uri: "todo://archive" }), {});
    expect(response.status).toBe(403);
  });

  it("applies every rule of both forms of a URI", async () => {
    const { send, message } = await setup();
    const response = await send(message("resources/read", { uri: "todo://arch\tive" }), {});
    expect(response.status).toBe(403);
  });

  it("refuses an unknown method that names an entry", async () => {
    const { send, message } = await setup();
    expect((await send(message("tools/run", { name: "plain" }), {})).status).toBe(403);
  });

  it("lists the rules as the caller when they differ per caller", async () => {
    const seen: (string | undefined)[] = [];
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const handler = createMcpHandler(server);
    const gate = new ZitadelMcpGate(
      auth,
      {
        fetch: (request, options) => {
          seen.push(options?.authInfo?.clientId);
          return handler.fetch(request, options);
        },
      },
      { resourceUrl: url as never, audiences: [issuer.clientId as never], rulesPerRequest: true },
    );
    const headers = {
      "content-type": "application/json",
      accept: "application/json, text/event-stream",
      authorization: `Bearer ${await issuer.token({ client_id: "agent" })}`,
    };
    const body = JSON.stringify({
      jsonrpc: "2.0",
      id: 1,
      method: "tools/call",
      params: { name: "plain" },
    });
    await gate.fetch(new Request(url, { method: "POST", headers, body }));
    expect(seen).toEqual(["agent", "agent", "agent", "agent", "agent"]);
  });

  it("refuses a batch", async () => {
    const { send, message } = await setup();
    expect((await send([message("ping")])).status).toBe(400);
  });

  it.each([
    ['{"method":"ping","method":"tools/call"}', 400],
    [`{"a":"${"x".repeat(70_000)}"}`, 413],
    ["[]", 400],
  ])("refuses the body %#", async (body, status) => {
    const { send } = await setup({ bodyLimit: 64 * 1024 });
    expect((await send(body)).status).toBe(status);
  });

  it("refuses another host and a session request without a token", async () => {
    const { gate, send, message } = await setup();
    expect((await send(message("ping"), undefined, { host: "evil.example" })).status).toBe(421);
    expect((await gate.fetch(new Request(url))).status).toBe(401);
  });
});

describe("ZitadelMcpGate with a policy decision point", () => {
  async function policy(allowed: boolean | Error = true) {
    const evaluate = vi.fn<ZitadelCoazEvaluator["evaluate"]>(async (questions) => {
      if (allowed instanceof Error) {
        throw allowed;
      }
      return questions.map(() => ({ allowed }));
    });
    return { evaluate, ...(await setup({ coaz: { evaluate } })) };
  }

  it("asks the declared mapping of a tool, filled from the call", async () => {
    const { call, evaluate } = await policy();
    expect((await call("refund", {}, { team_id: "i1" })).status).toBe(200);
    const [questions] = evaluate.mock.calls[0] ?? [];
    expect(questions?.map((one) => [one.action, one.resource.id])).toEqual([
      ["refund", "i1"],
      ["audit", "i1"],
    ]);
    expect(questions?.[0]?.context).toEqual({ by: { sub: questions?.[0]?.subject.id } });
  });

  it.each([
    ["tools/call", { name: "plain" }, "tool", "plain"],
    ["tools/list", {}, "mcp_server", undefined],
    ["prompts/get", { name: "$token.sub" }, "prompt", "$token.sub"],
  ])("asks the default question of %s", async (method, params, type, id) => {
    const { send, message, evaluate } = await policy();
    await send(message(method, params), {});
    const question = evaluate.mock.calls[0]?.[0][0];
    if (method !== "prompts/get") {
      expect(question).toMatchObject({ action: method, resource: { type } });
      expect(question?.resource.id).toBe(id ?? question?.resource.id);
    } else {
      // There is no such prompt, so the rule check refuses it first.
      expect(question).toBeUndefined();
    }
  });

  it.each([
    [false, -32001, "permission_missing"],
    [new Error("down"), -32603, "permission_missing"],
  ])("answers %s with %s", async (allowed, code, text) => {
    const { call } = await policy(allowed);
    const response = await call("plain", {});
    await expect(response.json()).resolves.toEqual({
      jsonrpc: "2.0",
      id: 1,
      error: { code, message: text },
    });
  });

  it("answers a mapping that cannot be filled with -32602", async () => {
    const { call, evaluate } = await policy();
    const response = await call("refund", {}, {});
    await expect(response.json()).resolves.toMatchObject({ error: { code: -32602 } });
    expect(evaluate).not.toHaveBeenCalled();
  });

  it("refuses a method that the binding does not name, and skips pings", async () => {
    const { send, message, evaluate } = await policy();
    const unknown = await send(message("other/thing"), {});
    await expect(unknown.json()).resolves.toMatchObject({ error: { code: -32001 } });
    await send(message("ping"), {});
    await send(message("tools/list"));
    expect(evaluate).not.toHaveBeenCalled();
  });

  it("refuses a malformed mapping", async () => {
    const { call } = await policy();
    expect((await call("policy", {})).status).toBe(500);
  });
});

describe("ZitadelMcpGate and subscriptions", () => {
  const listen = (uris: unknown) => ({
    jsonrpc: "2.0",
    id: 1,
    method: "subscriptions/listen",
    params: { notifications: { resourceSubscriptions: uris } },
  });

  it.each([
    [["todo://archive"], 403],
    [["nothing://x"], 403],
    [[1], 400],
  ])("applies the rule of each resource in %j", async (uris, status) => {
    const { send } = await setup();
    expect((await send(listen(uris), {})).status).toBe(status);
  });
});

describe("ZitadelMcpGate and changed lists", () => {
  it("reads the rules again after list_changed, also across chunks", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    let lists = 0;
    let announce = false;
    const gate = new ZitadelMcpGate(
      auth,
      {
        fetch: async (_request, options) => {
          const { method } = (options?.parsedBody ?? {}) as { method?: string };
          if (method === undefined) {
            lists++;
            return Response.json({ result: { tools: [{ name: "a" }] } });
          }
          if (!announce) {
            return Response.json({});
          }
          const text = 'data: {"method":"notifications/tools/list_changed"}\n\n';
          const parts = [text.slice(0, 30), text.slice(30)];
          return new Response(
            new ReadableStream({
              start(controller) {
                for (const part of parts) {
                  controller.enqueue(new TextEncoder().encode(part));
                }
                controller.close();
              },
            }),
            { headers: { "content-type": "text/event-stream" } },
          );
        },
      },
      {
        resourceUrl: ZitadelResourceUrl.from(url),
        audiences: [ZitadelAudience.from(issuer.clientId)],
      },
    );
    const call = async () => {
      const response = await gate.fetch(
        new Request(url, {
          method: "POST",
          headers: { authorization: `Bearer ${await issuer.token({})}` },
          body: JSON.stringify({
            jsonrpc: "2.0",
            id: 1,
            method: "tools/call",
            params: { name: "a" },
          }),
        }),
      );
      await response.text();
    };
    await call();
    await call();
    const once = lists;
    announce = true;
    await call();
    await call();
    expect(lists).toBe(once * 2);
  });
});

describe("ZitadelMcpGate proofs", () => {
  async function call(options: Partial<ZitadelMcpGateOptions>, claims: Record<string, unknown>) {
    const { issuer, gate } = await setup(options);
    const token = await issuer.token(claims);
    return gate.fetch(
      new Request(url, { method: "GET", headers: { authorization: `Bearer ${token}` } }),
    );
  }

  it("refuses a token that is bound to a key without a checker", async () => {
    expect((await call({}, { cnf: { jkt: "x" } })).status).toBe(401);
  });

  it("asks every checker", async () => {
    const seen: unknown[] = [];
    const proofs = [
      {
        check: (_request: Request, claims: Record<string, unknown>) => {
          seen.push(claims.sub);
          return Promise.reject(new ZitadelAuthError("proof_invalid", {}));
        },
      },
    ];
    expect((await call({ proofs }, {})).status).toBe(401);
    expect(seen).toEqual(["user-1"]);
  });
});

describe("the shared MCP vectors", () => {
  type Rule = Record<string, unknown> | string | null;
  type Caller = { team: string; roles: string[]; scopes: string[]; mfa: boolean };
  type Case = {
    name: string;
    caller: string | null;
    status: number;
    body?: unknown;
    request?: string;
    requestBase64?: string;
    contains?: string;
  };
  const file = JSON.parse(
    readFileSync(new URL("../../../auth-testdata/vectors/mcp.json", import.meta.url), "utf8"),
  ) as {
    rules: Record<string, Rule>;
    malformedRules: Rule[];
    resources: Record<string, Rule>;
    prompts: Record<string, Rule>;
    callers: Record<string, Caller>;
    cases: Case[];
  };
  const meta = (value: Rule) => (value === null ? undefined : { "com.zitadel/access": value });
  const made = () => {
    const server = new McpServer({ name: "vectors", version: "1" });
    const rules = [
      ...Object.entries(file.rules).map(([name, value]) => [name, meta(value)] as const),
      // A rule that is `null` is broken, and not a missing rule.
      ...file.malformedRules.map(
        (value, index) => [`malformed${index}`, { "com.zitadel/access": value }] as const,
      ),
    ];
    for (const [name, value] of rules) {
      server.registerTool(
        name,
        {
          inputSchema: z.object({ team_id: z.string().optional() }),
          ...(value && { _meta: value }),
        },
        async () => ({ content: [{ type: "text" as const, text: name }] }),
      );
    }
    for (const [uri, value] of Object.entries(file.resources)) {
      server.registerResource(uri, uri, { _meta: meta(value) }, async () => ({ contents: [] }));
    }
    for (const [name, value] of Object.entries(file.prompts)) {
      server.registerPrompt(name, { _meta: meta(value) }, async () => ({ messages: [] }));
    }
    return server;
  };

  async function gate() {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const protectedServer = new ZitadelMcpGate(auth, createMcpHandler(made), {
      resourceUrl: ZitadelResourceUrl.from(url),
    });
    return async (one: { caller: string | null; body: BodyInit }) => {
      const caller = one.caller === null ? undefined : file.callers[one.caller];
      const token =
        caller &&
        (await issuer.token({
          sub: one.caller,
          aud: [url],
          scope: caller.scopes.join(" "),
          amr: caller.mfa ? ["pwd", "mfa"] : ["pwd"],
          auth_time: Math.floor(issuer.clock.now().getTime() / 1000),
          "urn:zitadel:iam:user:resourceowner:id": caller.team,
          "urn:zitadel:iam:org:project:roles": Object.fromEntries(
            caller.roles.map((role) => [role, { [caller.team]: "x" }]),
          ),
        }));
      return protectedServer.fetch(
        new Request(url, {
          method: "POST",
          headers: {
            "content-type": "application/json",
            accept: "application/json, text/event-stream",
            ...(token && { authorization: `Bearer ${token}` }),
          },
          body: one.body,
        }),
      );
    };
  }

  it.each(file.cases)("$name", async (one) => {
    const send = await gate();
    const body = one.requestBase64
      ? Buffer.from(one.requestBase64, "base64")
      : (one.request ?? JSON.stringify(one.body));
    const response = await send({ caller: one.caller, body });
    expect(response.status).toBe(one.status);
    const answer = (await response.text()) + response.headers.get("www-authenticate");
    expect(answer).toContain(one.contains ?? "");
  });

  it.each(file.malformedRules.map((value, index) => [JSON.stringify(value), index] as const))(
    "answers the broken rule %s with 500",
    async (_text, index) => {
      const send = await gate();
      const response = await send({
        caller: "boss",
        body: JSON.stringify({
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: { name: `malformed${index}`, arguments: {} },
        }),
      });
      expect(response.status).toBe(500);
    },
  );
});
