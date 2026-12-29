import { ZitadelCelSubset } from "../../src/authzen/authzen.ts";
import { fillCoaz } from "../../src/policy/coaz.ts";
import { createMcpHandler, McpServer, ResourceTemplate } from "@modelcontextprotocol/server";
import { z } from "zod";
import { ZitadelAuth } from "../../src/auth.ts";
import type { ZitadelCoazEvaluator } from "../../src/authzen/authzen.ts";
import { ZitadelAudience, ZitadelResourceUrl } from "../../src/identifier/identifier.ts";
import { create } from "../../src/policy/policy.ts";
import {
  caller,
  ZitadelMcpEndpoint,
  type ZitadelMcpEndpointOptions,
} from "../../src/policy/endpoint.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/index.ts";

const url = "https://mcp.example.com/mcp";
function server(): McpServer {
  const made = new McpServer({ name: "todos", version: "1" });
  const reply = (text: string) => ({ content: [{ type: "text" as const, text }] });
  const tool = (name: string, meta?: Record<string, unknown>) =>
    made.registerTool(
      name,
      { inputSchema: z.object({ team_id: z.string().optional() }), ...(meta && { _meta: meta }) },
      async (_input, context) => reply(`${name} by ${caller(context)?.id ?? "nobody"}`),
    );
  tool("open", create({ public: true }));
  tool("plain");
  tool("admin", create({ roles: ["admin"] }));
  tool("scoped", create({ scopes: ["todos:delete"] }));
  tool("own_team", create({ team: { argument: "team_id" } }));
  tool("strong", create({ login: { mfa: true } }));
  tool("policy", { "net.openid.authzen/coaz-mcp": {} });
  tool(
    "refund",
    create({
      coaz: [
        {
          action: { name: "refund" },
          resource: { type: "invoice", id: "$params.arguments.team_id" },
          context: { by: { agent: "$token.?missing", sub: "$token.sub" } },
        },
        {
          action: { name: "audit" },
          resource: { type: "invoice", id: "$params.arguments.team_id" },
          context: { by: { agent: "$token.?missing", sub: "$token.sub" } },
        },
      ],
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
    { _meta: create({ roles: ["admin"] }) },
    async () => ({
      contents: [{ uri: "todo://archive", text: "a" }],
    }),
  );
  return made;
}
async function setup(options: Partial<ZitadelMcpEndpointOptions> = {}) {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
  const gate = new ZitadelMcpEndpoint(auth, createMcpHandler(server), {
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
const decisionPoint = (() => {
  async function policy(allowed: boolean | Error = true) {
    const evaluate = vi.fn<ZitadelCoazEvaluator["evaluate"]>(async (questions) => {
      if (allowed instanceof Error) {
        throw allowed;
      }
      return questions.map(() => ({ allowed }));
    });
    return { evaluate, ...(await setup({ decider: { evaluate } })) };
  }
  return { policy };
})();

const bypass = (() => {
  const text = (value: string) => ({ content: [{ type: "text" as const, text: value }] });
  const mapping = create({
    coaz: [{ action: { name: "refund" }, resource: { type: "invoice", id: "1" } }],
  });
  const made = () => {
    const server = new McpServer({ name: "hard", version: "1" });
    const tool = (name: string, meta?: Record<string, unknown>) =>
      server.registerTool(name, { ...(meta && { _meta: meta }) }, async () => text(name));
    tool("plain");
    tool("pub", create({ public: true }));
    tool("mapped", mapping);
    tool("pubmapped", { ...create({ public: true }), ...mapping });
    tool("admin", create({ roles: ["admin"] }));
    tool("owner_team", create({ team: { required: true } }));
    tool("scoped", create({ scopes: ["todos:delete"] }));
    tool("machine", create({ callers: ["service"] }));
    const read = async (uri: URL) => ({ contents: [{ uri: uri.href, text: "secret" }] });
    server.registerResource(
      "one",
      new ResourceTemplate("note://{id}", { list: undefined }),
      { _meta: create({ roles: ["admin"] }) },
      read,
    );
    server.registerResource(
      "rest",
      new ResourceTemplate("note://{+rest}", { list: undefined }),
      { _meta: create({ public: true }) },
      read,
    );
    server.registerResource(
      "file",
      new ResourceTemplate("https://files.example/{+path}", { list: undefined }),
      {},
      read,
    );
    server.registerResource(
      "mapped",
      new ResourceTemplate("todo://{id}", { list: undefined }),
      {
        _meta: {
          "net.openid.authzen/coaz-mcp": {
            evaluation: {
              action: { name: "watch" },
              resource: { type: "todo", id: "$params.uri" },
            },
          },
        },
      },
      read,
    );
    server.registerResource(
      "hidden",
      "note://hidden",
      { _meta: create({ public: true }) },
      async () => ({
        contents: [],
      }),
    );
    server.registerPrompt("ask", { _meta: create({ roles: ["admin"] }) }, async () => ({
      messages: [],
    }));
    return server;
  };
  const team = { "urn:zitadel:iam:user:resourceowner:id": "t" };
  async function hard(
    options: Partial<ZitadelMcpEndpointOptions> = {},
    handler: ConstructorParameters<typeof ZitadelMcpEndpoint>[1] = createMcpHandler(made),
  ) {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const gate = new ZitadelMcpEndpoint(auth, handler, {
      resourceUrl: ZitadelResourceUrl.from(url),
      audiences: [ZitadelAudience.from(issuer.clientId)],
      ...options,
    });
    const request = async (
      method: string,
      params: object = {},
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
          body: JSON.stringify({ jsonrpc: "2.0", id: 1, method, params }),
        }),
      );
    return { issuer, gate, request };
  }
  const names = async (response: Response, key: string) => {
    const raw = await response.text();
    const data = raw.split("\n").find((line) => line.startsWith("data:"));
    const answer = JSON.parse(data?.slice(5) ?? raw) as { result: Record<string, unknown> };
    const list = Object.values(answer.result).find(Array.isArray) as Record<string, string>[];
    return list.map((one) => one[key]).sort();
  };
  function pdp(allowed = true) {
    const evaluate = vi.fn<ZitadelCoazEvaluator["evaluate"]>(async (questions) =>
      questions.map(() => ({ allowed })),
    );
    const asked = () => evaluate.mock.calls.flatMap(([questions]) => questions);
    return { decider: { evaluate }, evaluate, asked };
  }
  const exact = () => {
    const server = new McpServer({ name: "exact", version: "1" });
    const read = async (uri: URL) => ({ contents: [{ uri: uri.href, text: "secret" }] });
    server.registerResource(
      "any",
      new ResourceTemplate("{+uri}", { list: undefined }),
      { _meta: create({ public: true }) },
      read,
    );
    for (const uri of ["https://files.example/admin", "note://files.example/admin"]) {
      server.registerResource(uri, uri, { _meta: create({ roles: ["owner"] }) }, read);
    }
    return server;
  };
  const listen = (count: number) => ({
    notifications: {
      resourceSubscriptions: Array.from({ length: count }, (_, at) => `todo://${at}`),
    },
  });
  const sessionful = {
    fetch: async (request: Request) =>
      new Response(null, {
        headers: request.headers.has("mcp-session-id") ? {} : { "mcp-session-id": "s1" },
      }),
  };
  const session = { "mcp-session-id": "s1" };
  const visible = () => {
    const server = new McpServer({ name: "visible", version: "1" });
    const read = async () => ({ contents: [] });
    const ask = async () => ({ messages: [] });
    for (const [name, everyone] of [
      ["shown", true],
      ["hidden", false],
      ["unset", undefined],
    ] as const) {
      const meta = {
        _meta: create({
          roles: ["admin"],
          ...(everyone !== undefined && { visibleToEveryone: everyone }),
        }),
      };
      server.registerTool(name, meta, async () => ({ content: [] }));
      server.registerPrompt(name, meta, ask);
      server.registerResource(name, `note://${name}`, meta, read);
      server.registerResource(
        `${name}-template`,
        new ResourceTemplate(`${name}://{id}`, { list: undefined }),
        meta,
        read,
      );
    }
    return server;
  };
  // A resource and a template that matches it.
  const overlap =
    (own: boolean | undefined, template: boolean | undefined, roles = ["admin"]) =>
    () => {
      const server = new McpServer({ name: "under", version: "1" });
      const read = async () => ({ contents: [] });
      const meta = (everyone: boolean | undefined) => ({
        _meta: create({ roles, ...(everyone !== undefined && { visibleToEveryone: everyone }) }),
      });
      server.registerResource("one", "note://one", meta(own), read);
      server.registerResource(
        "all",
        new ResourceTemplate("note://{id}", { list: undefined }),
        meta(template),
        read,
      );
      return server;
    };
  return {
    text,
    mapping,
    made,
    team,
    hard,
    names,
    pdp,
    exact,
    listen,
    sessionful,
    session,
    visible,
    overlap,
  };
})();

describe("Coaz", () => {
  it("asks the declared mapping of a tool, filled from the call", async () => {
    const { policy } = decisionPoint;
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
  ] as const)("asks the default question of %s", async (method, params, type, id) => {
    const { policy } = decisionPoint;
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
  ] as const)("answers %s with %s", async (allowed, code, text) => {
    const { policy } = decisionPoint;
    const { call } = await policy(allowed);
    const response = await call("plain", {});
    await expect(response.json()).resolves.toEqual({
      jsonrpc: "2.0",
      id: 1,
      error: { code, message: text },
    });
  });

  it("answers a mapping that cannot be filled with -32602", async () => {
    const { policy } = decisionPoint;
    const { call, evaluate } = await policy();
    const response = await call("refund", {}, {});
    await expect(response.json()).resolves.toMatchObject({ error: { code: -32602 } });
    expect(evaluate).not.toHaveBeenCalled();
  });

  it("refuses a method that the binding does not name, and skips pings", async () => {
    const { policy } = decisionPoint;
    const { send, message, evaluate } = await policy();
    const unknown = await send(message("other/thing"), {});
    await expect(unknown.json()).resolves.toMatchObject({ error: { code: -32001 } });
    await send(message("ping"), {});
    await send(message("tools/list"));
    expect(evaluate).not.toHaveBeenCalled();
  });

  it("refuses a malformed mapping", async () => {
    const { policy } = decisionPoint;
    const { call } = await policy();
    expect((await call("policy", {})).status).toBe(500);
  });

  it("asks about the URI that the SDK serves", async () => {
    const { hard, pdp } = bypass;
    const policy = pdp();
    const { request } = await hard(policy);
    await request("resources/read", { uri: "https://files.example/a b" }, {});
    expect(policy.asked().map((one) => one.resource.id)).toEqual(["https://files.example/a%20b"]);
  });

  it("asks about both forms of a subscribed URI", async () => {
    const { hard, pdp } = bypass;
    const policy = pdp();
    const { request } = await hard(policy);
    await request("resources/subscribe", { uri: "https://files.example/a b" }, {});
    expect(policy.asked().map((one) => one.resource.id)).toEqual([
      "https://files.example/a b",
      "https://files.example/a%20b",
    ]);
  });

  it("declares a mapping with the caller as the subject", async () => {
    const meta = create({
      coaz: [{ action: { name: "read" }, resource: { type: "doc", id: "1" } }],
    });
    expect(meta).toHaveProperty(
      ["net.openid.authzen/coaz-mcp", "evaluation", "subject", "id"],
      "$token.sub",
    );
  });

  it("refuses a mapping that has no resource", async () => {
    expect(() => create({ coaz: [{ action: { name: "read" } } as never] })).toThrow(
      "config_invalid",
    );
  });
});

describe("AnonymousCallersDoNotSkipThePolicy", () => {
  it("needs a token for a mapped tool when a decision point decides", async () => {
    const { hard, pdp } = bypass;
    const { request } = await hard(pdp(false));
    expect((await request("tools/call", { name: "pubmapped" })).status).toBe(401);
  });

  it.each([
    ["tools/list", "name", ["plain", "pub"]],
    ["prompts/list", "name", []],
    // The template of the admins matches the only resource.
    ["resources/list", "uri", []],
    [
      "resources/templates/list",
      "uriTemplate",
      ["https://files.example/{+path}", "note://{+rest}"],
    ],
  ] as const)(
    "answers %s without a token next to a decision point",
    async (method, key, expected) => {
      const { hard, names, pdp } = bypass;
      const policy = pdp(false);
      const { request } = await hard(policy);
      await expect(names(await request(method), key)).resolves.toEqual(expected);
      expect(policy.evaluate).not.toHaveBeenCalled();
    },
  );

  it("lists to a caller without a token also what is visible to everyone", async () => {
    const { hard, names, pdp } = bypass;
    const { request } = await hard({ ...pdp(false), visibleToEveryone: true });
    await expect(names(await request("tools/list"), "name")).resolves.toEqual([
      "admin",
      "machine",
      "mapped",
      "owner_team",
      "plain",
      "pub",
      "pubmapped",
      "scoped",
    ]);
  });

  it("needs a token for a list when anonymous listing is off next to a decision point", async () => {
    const { hard, pdp } = bypass;
    const { request } = await hard({ ...pdp(), anonymousListing: false });
    expect((await request("tools/list")).status).toBe(401);
  });

  it("lets a public tool without a mapping stay open next to a decision point", async () => {
    const { hard, pdp } = bypass;
    const { request } = await hard(pdp(false));
    await expect((await request("tools/call", { name: "pub" })).text()).resolves.toContain("pub");
  });
});

describe("SubscriptionsFollowTheMappings", () => {
  it("takes 19 subscriptions, with the notifications and the mapping in the questions", async () => {
    const { hard, pdp, listen } = bypass;
    const policy = pdp();
    const { request } = await hard(policy);
    const params = listen(19);
    await (await request("subscriptions/listen", params, {})).body?.cancel();
    expect(policy.asked().map((one) => [one.action, one.context.notifications])).toEqual([
      ["subscriptions/listen", params.notifications],
      ...Array.from({ length: 19 }, () => ["watch", undefined]),
    ]);
  });

  it("refuses 20 subscriptions of one call, and asks nothing", async () => {
    const { hard, pdp, listen } = bypass;
    const policy = pdp();
    const { request } = await hard(policy);
    expect((await request("subscriptions/listen", listen(20), {})).status).toBe(400);
    expect(policy.evaluate).not.toHaveBeenCalled();
  });
});

const vectors = {
  token: {
    sub: "ada",
    aud: ["x"],
  },
  params: {
    name: "refund",
    arguments: {
      invoiceId: "7",
      amount: 2,
    },
  },
  expressions: [
    {
      expression: "token.sub",
      value: "ada",
    },
    {
      expression: "params.arguments.invoiceId",
      value: "7",
    },
    {
      expression: "params.arguments.amount",
      value: 2,
    },
    {
      expression: "params.name",
      value: "refund",
    },
    {
      expression: "'text'",
      value: "text",
    },
    {
      expression: "12",
      value: 12,
    },
    {
      expression: "true",
      value: true,
    },
    {
      expression: "token.?client_id",
      absent: true,
    },
  ],
  refused: [
    "token.client_id",
    "size(token.sub)",
    "token.sub + 'a'",
    "other.x",
    "token",
    "params.arguments.invoiceId.more",
  ],
  mapping: {
    "net.openid.authzen/coaz-mcp": {
      evaluation: {
        subject: {
          type: "identity",
          id: "$token.sub",
        },
        action: {
          name: "can_refund",
        },
        resource: {
          type: "invoice",
          id: "$params.arguments.invoiceId",
        },
        context: {
          agent: "$token.?nothing",
          amount: "$params.arguments.amount",
          literal: "$$5",
        },
      },
    },
  },
  evaluation: {
    subject: {
      type: "identity",
      id: "ada",
    },
    action: {
      name: "can_refund",
    },
    resource: {
      type: "invoice",
      id: "7",
    },
    context: {
      amount: 2,
      literal: "$5",
    },
  },
} as {
  token: Record<string, unknown>;
  params: Record<string, unknown>;
  expressions: { expression: string; value?: unknown; absent?: boolean }[];
  refused: string[];
  mapping: Record<string, unknown>;
  evaluation: Record<string, unknown> & { action: { name: string } };
};

describe("ANumericIdIsAuthorizedOnlyAsTheHandlerReadsIt", () => {
  const ask = (id: unknown) =>
    fillCoaz(
      { action: { name: "read" }, resource: { type: "doc", id: "$params.arguments.id" } },
      { token: { sub: "ada" }, params: { arguments: { id } } },
    ).resource.id;

  it.each([
    [42, "42"],
    [-7, "-7"],
    [9_007_199_254_740_991, "9007199254740991"],
  ])("authorizes the whole number %s", async (id, text) => {
    expect(ask(id)).toBe(text);
  });

  it.each([1.5, 1e-7, 9_007_199_254_740_992, 1e21, 1e30])("refuses the number %s", async (id) => {
    expect(() => ask(id)).toThrow("config_invalid (coaz)");
  });
});

describe("CoazVectors", () => {
  const run = (expression: string) =>
    ZitadelCelSubset.evaluate(`$${expression}`, { token: vectors.token, params: vectors.params });

  it.each(vectors.expressions)("$expression", async ({ expression, value, absent }) => {
    const found = run(expression);
    expect(found.present, expression).toBe(!absent);
    expect(absent ? undefined : found.value, expression).toEqual(value);
  });

  it.each(vectors.refused)("refuses %s", async (expression) => {
    expect(() => run(expression), expression).toThrow();
  });
});

describe("CoazMappingVectors", () => {
  it("asks the decision point as the shared mapping says", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const asked: Record<string, unknown>[] = [];
    const evaluate: ZitadelCoazEvaluator["evaluate"] = async (questions) => {
      asked.push(...(questions as unknown as Record<string, unknown>[]));
      return questions.map(() => ({ allowed: true }));
    };
    const gate = new ZitadelMcpEndpoint(
      auth,
      createMcpHandler(() => {
        const made = new McpServer({ name: "billing", version: "1" });
        made.registerTool(
          "refund",
          {
            inputSchema: z.object({ invoiceId: z.string(), amount: z.number() }),
            _meta: vectors.mapping,
          },
          async () => ({ content: [] }),
        );
        return made;
      }),
      {
        resourceUrl: ZitadelResourceUrl.from(url),
        audiences: [ZitadelAudience.from(issuer.clientId)],
        decider: { evaluate },
      },
    );
    const answer = await gate.fetch(
      new Request(url, {
        method: "POST",
        headers: {
          "content-type": "application/json",
          accept: "application/json, text/event-stream",
          authorization: `Bearer ${await issuer.token({ sub: "ada" })}`,
        },
        body: JSON.stringify({
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: { name: "refund", arguments: { invoiceId: "7", amount: 2 } },
        }),
      }),
    );
    expect(answer.status).toBe(200);
    const { action, ...rest } = vectors.evaluation;
    expect(asked).toEqual([{ ...rest, action: action.name }]);
  });
});
