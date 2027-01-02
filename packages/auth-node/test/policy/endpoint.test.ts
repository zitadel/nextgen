import { ZitadelSealer, ZitadelSecret } from "../../src/credential/credential.ts";
import { ZitadelDPoPChecker, ZitadelDPoPSender } from "../../src/proof/dpop.ts";
import { ZitadelReplayGuard } from "../../src/proof/replay.ts";
import {
  ZitadelHttpSignatureChecker,
  ZitadelHttpSignatureSender,
} from "../../src/proof/signature.ts";
import { fakeSigner, testSecret } from "../../src/testkit/fakes.ts";
import { ZitadelAttributes } from "../../src/telemetry/telemetry.ts";
import { diagnostics } from "../../src/telemetry/channel.ts";
import {
  createMcpHandler,
  McpServer,
  ResourceTemplate,
  WebStandardStreamableHTTPServerTransport,
} from "@modelcontextprotocol/server";
import { z } from "zod";
import { ZitadelAuth } from "../../src/auth.ts";
import { ZitadelAuthError } from "../../src/failure/failure.ts";
import {
  ZitadelAudience,
  ZitadelResourceUrl,
  ZitadelScope,
} from "../../src/identifier/identifier.ts";
import { create } from "../../src/policy/policy.ts";
import { ZitadelAccessToken } from "../../src/credential/credential.ts";
import { ZitadelV4Dialect, ZitadelV5Dialect, ZitadelPrincipal } from "../../src/dialect/dialect.ts";
import {
  caller,
  ZitadelMcpEndpoint,
  type ZitadelMcpEndpointOptions,
} from "../../src/policy/endpoint.ts";
import { ZitadelMemoryCache } from "../../src/port/port.ts";
import type {
  ZitadelAnswer,
  ZitadelDecider,
  ZitadelQuestion,
  ZitadelSubject,
} from "../../src/permission/permission.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/index.ts";

const url = "https://mcp.example.com/mcp";
const roles = {
  "urn:zitadel:iam:org:project:roles": { admin: { t: "x" } },
  roles: ["admin"],
  team_id: "t",
};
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
async function setup(options: Partial<ZitadelMcpEndpointOptions> = {}, decider?: ZitadelDecider) {
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), {
    fetch: issuer.fetch,
    clock: issuer.clock,
    dialect: new ZitadelV4Dialect(),
    ...(decider === undefined ? {} : { decider }),
  });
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
const bypass = (() => {
  const text = (value: string) => ({ content: [{ type: "text" as const, text: value }] });
  const made = () => {
    const server = new McpServer({ name: "hard", version: "1" });
    const tool = (name: string, meta?: Record<string, unknown>) =>
      server.registerTool(name, { ...(meta && { _meta: meta }) }, async () => text(name));
    tool("plain");
    tool("pub", create({ public: true }));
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
    decider?: ZitadelDecider,
  ) {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      dialect: new ZitadelV4Dialect(),
      ...(decider === undefined ? {} : { decider }),
    });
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
    made,
    team,
    hard,
    names,
    exact,
    listen,
    sessionful,
    session,
    visible,
    overlap,
  };
})();

const proofCalls = (() => {
  async function call(
    options: Partial<ZitadelMcpEndpointOptions>,
    claims: Record<string, unknown>,
  ) {
    const { issuer, gate } = await setup(options);
    const token = await issuer.token(claims);
    return gate.fetch(
      new Request(url, { method: "GET", headers: { authorization: `Bearer ${token}` } }),
    );
  }
  return { call };
})();

const subscriptions = (() => {
  const listen = (uris: unknown) => ({
    jsonrpc: "2.0",
    id: 1,
    method: "subscriptions/listen",
    params: { notifications: { resourceSubscriptions: uris } },
  });
  return { listen };
})();

const mcpVectors = (() => {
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
  const file = {
    rules: {
      open: {
        public: true,
      },
      plain: null,
      admin: {
        roles: ["admin", "owner"],
      },
      scoped: {
        scopes: ["todos:delete"],
      },
      strong: {
        login: {
          mfa: true,
        },
      },
      team: {
        team: {
          argument: "team_id",
        },
      },
      broken: {
        public: "yes",
      },
    },
    callers: {
      ada: {
        team: "acme",
        roles: [],
        scopes: [],
        mfa: false,
      },
      boss: {
        team: "acme",
        roles: ["admin", "owner"],
        scopes: ["todos:delete"],
        mfa: true,
      },
      lead: {
        team: "acme",
        roles: ["owner"],
        scopes: [],
        mfa: false,
      },
    },
    malformedRules: [
      {
        rols: ["a"],
      },
      {
        public: "false",
      },
      {
        roles: [""],
      },
      {
        login: {
          maxAgeSeconds: 0,
        },
      },
      {
        callers: [],
      },
      {
        callers: ["robot"],
      },
      {
        public: true,
        roles: ["a"],
      },
      "public",
      null,
    ],
    cases: [
      {
        name: "list without a token",
        caller: null,
        status: 200,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/list",
        },
        contains: "open",
      },
      {
        name: "public without a token",
        caller: null,
        status: 200,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "open",
            arguments: {},
          },
        },
      },
      {
        name: "no token",
        caller: null,
        status: 401,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "plain",
            arguments: {},
          },
        },
        contains: "resource_metadata",
      },
      {
        name: "unknown tool without a token",
        caller: null,
        status: 401,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "nope",
            arguments: {},
          },
        },
      },
      {
        name: "token",
        caller: "ada",
        status: 200,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "plain",
            arguments: {},
          },
        },
      },
      {
        name: "no role",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "admin",
            arguments: {},
          },
        },
      },
      {
        name: "role",
        caller: "boss",
        status: 200,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "admin",
            arguments: {},
          },
        },
      },
      {
        name: "one of the two roles",
        caller: "lead",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "admin",
            arguments: {},
          },
        },
      },
      {
        name: "no scope",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "scoped",
            arguments: {},
          },
        },
        contains: "insufficient_scope",
      },
      {
        name: "scope",
        caller: "boss",
        status: 200,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "scoped",
            arguments: {},
          },
        },
      },
      {
        name: "weak login",
        caller: "ada",
        status: 401,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "strong",
            arguments: {},
          },
        },
        contains: "insufficient_user_authentication",
      },
      {
        name: "strong login",
        caller: "boss",
        status: 200,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "strong",
            arguments: {},
          },
        },
      },
      {
        name: "own team",
        caller: "ada",
        status: 200,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "team",
            arguments: {
              team_id: "acme",
            },
          },
        },
      },
      {
        name: "other team",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "team",
            arguments: {
              team_id: "evil",
            },
          },
        },
      },
      {
        name: "unknown tool",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "nope",
            arguments: {},
          },
        },
      },
      {
        name: "unknown resource subscription",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "subscriptions/listen",
          params: {
            notifications: {
              resourceSubscriptions: ["todo://x"],
            },
          },
        },
      },
      {
        name: "unknown completion reference",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "completion/complete",
          params: {
            ref: {
              type: "ref/other",
            },
          },
        },
      },
      {
        name: "subscribe to unknown resource",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/subscribe",
          params: {
            uri: "todo://x",
          },
        },
      },
      {
        name: "broken rule",
        caller: "ada",
        status: 500,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: {
            name: "broken",
            arguments: {},
          },
        },
      },
      {
        name: "repeated key",
        caller: "boss",
        status: 400,
        request: '{"jsonrpc":"2.0","id":1,"method":"ping","method":"tools/call"}',
      },
      {
        name: "key in another case",
        caller: "boss",
        status: 400,
        request: '{"jsonrpc":"2.0","id":1,"Method":"tools/call"}',
      },
      {
        name: "name in another case",
        caller: "boss",
        status: 400,
        request: '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"NAME":"admin"}}',
      },
      {
        name: "batch",
        caller: "boss",
        status: 400,
        request: '[{"jsonrpc":"2.0","id":1,"method":"ping"}]',
      },
      {
        name: "resources/subscribe on a protected resource",
        caller: "ada",
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/subscribe",
          params: {
            uri: "todo://secret",
          },
        },
        status: 403,
      },
      {
        name: "resources/unsubscribe on a protected resource",
        caller: "ada",
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/unsubscribe",
          params: {
            uri: "todo://secret",
          },
        },
        status: 403,
      },
      {
        name: "resources/read on a protected resource",
        caller: "ada",
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/read",
          params: {
            uri: "todo://secret",
          },
        },
        status: 403,
      },
      {
        name: "completion on a protected prompt",
        caller: "ada",
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "completion/complete",
          params: {
            ref: {
              type: "ref/prompt",
              name: "audit",
            },
            argument: {
              name: "a",
              value: "",
            },
          },
        },
        status: 403,
      },
      {
        name: "protected prompt",
        caller: "ada",
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "prompts/get",
          params: {
            name: "audit",
          },
        },
        status: 403,
      },
      {
        name: "protected prompt with the role",
        caller: "boss",
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "prompts/get",
          params: {
            name: "audit",
          },
        },
        status: 200,
      },
      {
        name: "invalid UTF-8",
        caller: "boss",
        requestBase64:
          "eyJqc29ucnBjIjoiMi4wIiwiaWQiOjEsIm1ldGhvZCI6InRvb2xzL2NhbGwiLCJwYXJhbXMiOnsibmFtZSI6ImFkbf9pbiJ9fQ==",
        status: 400,
      },
      {
        name: "completion on a protected resource template",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "completion/complete",
          params: {
            ref: {
              type: "ref/resource",
              uri: "todo://item/{id}",
            },
            argument: {
              name: "id",
              value: "1",
            },
          },
        },
      },
      {
        name: "read of a protected resource template",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/read",
          params: {
            uri: "todo://item/7",
          },
        },
      },
      {
        name: "a template serves another address",
        caller: "ada",
        status: 200,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/read",
          params: {
            uri: "doc://public",
          },
        },
      },
      {
        name: "the static resource with the role",
        caller: "boss",
        status: 200,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/read",
          params: {
            uri: "doc://secret",
          },
        },
      },
      {
        name: "another spelling of a static resource: doc://secret/",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/read",
          params: {
            uri: "doc://secret/",
          },
        },
      },
      {
        name: "another spelling of a static resource: doc://secret?x=1",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/read",
          params: {
            uri: "doc://secret?x=1",
          },
        },
      },
      {
        name: "another spelling of a static resource: doc://./secret",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/read",
          params: {
            uri: "doc://./secret",
          },
        },
      },
      {
        name: "another spelling of a static resource: doc://../secret",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/read",
          params: {
            uri: "doc://../secret",
          },
        },
      },
      {
        name: "another spelling of a static resource: doc:///secret",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/read",
          params: {
            uri: "doc:///secret",
          },
        },
      },
      {
        name: "another spelling of a static resource: doc:/secret",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/read",
          params: {
            uri: "doc:/secret",
          },
        },
      },
      {
        name: "another spelling of a static resource: doc:secret",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/read",
          params: {
            uri: "doc:secret",
          },
        },
      },
      {
        name: "another spelling of a static resource: doc://%2E/secret",
        caller: "ada",
        status: 403,
        body: {
          jsonrpc: "2.0",
          id: 1,
          method: "resources/read",
          params: {
            uri: "doc://%2E/secret",
          },
        },
      },
    ],
    resources: {
      "doc://secret": {
        roles: ["owner"],
      },
      "todo://secret": {
        roles: ["owner"],
      },
    },
    prompts: {
      audit: {
        roles: ["owner"],
      },
    },
    resourceTemplates: {
      "doc://{+path}": {},
      "todo://item/{id}": {
        roles: ["owner"],
      },
    },
  } as {
    rules: Record<string, Rule>;
    malformedRules: Rule[];
    resources: Record<string, Rule>;
    prompts: Record<string, Rule>;
    resourceTemplates: Record<string, Rule>;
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
    // A template without a rule, so that only the gate keeps another spelling
    // of a single resource from it.
    for (const [uri, value] of Object.entries(file.resourceTemplates)) {
      server.registerResource(
        uri,
        new ResourceTemplate(uri, { list: undefined }),
        { _meta: meta(Object.keys(value as object).length === 0 ? null : value) },
        async () => ({ contents: [] }),
      );
    }
    for (const [name, value] of Object.entries(file.prompts)) {
      server.registerPrompt(name, { _meta: meta(value) }, async () => ({ messages: [] }));
    }
    return server;
  };
  async function gate() {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      dialect: new ZitadelV4Dialect(),
    });
    const protectedServer = new ZitadelMcpEndpoint(auth, createMcpHandler(made), {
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
  return { file, meta, made, gate };
})();

const sharedVectors = (() => {
  const shared = {
    callers: {
      ada: {
        team: "acme",
        roles: [],
        scopes: [],
      },
      boss: {
        team: "acme",
        roles: ["admin"],
        scopes: ["todos:delete"],
      },
    },
    visibility: {
      entries: {
        open: {
          public: true,
        },
        plain: null,
        admin: {
          roles: ["admin"],
        },
        admin_shown: {
          roles: ["admin"],
          visibleToEveryone: true,
        },
        admin_hidden: {
          roles: ["admin"],
          visibleToEveryone: false,
        },
        team_shown: {
          team: {
            required: true,
          },
          visibleToEveryone: true,
        },
        scoped: {
          scopes: ["todos:delete"],
        },
        plain_shown: {
          visibleToEveryone: true,
        },
      },
      lists: [
        {
          visibleToEveryone: false,
          caller: null,
          names: ["admin_shown", "open", "plain", "plain_shown", "team_shown"],
        },
        {
          visibleToEveryone: false,
          caller: "ada",
          names: ["admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"],
        },
        {
          visibleToEveryone: false,
          caller: "boss",
          names: [
            "admin",
            "admin_hidden",
            "admin_shown",
            "open",
            "plain",
            "plain_shown",
            "scoped",
            "team_shown",
          ],
        },
        {
          visibleToEveryone: true,
          caller: null,
          names: ["admin", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"],
        },
        {
          visibleToEveryone: true,
          caller: "ada",
          names: ["admin", "admin_shown", "open", "plain", "plain_shown", "scoped", "team_shown"],
        },
        {
          visibleToEveryone: true,
          caller: "boss",
          names: [
            "admin",
            "admin_hidden",
            "admin_shown",
            "open",
            "plain",
            "plain_shown",
            "scoped",
            "team_shown",
          ],
        },
      ],
      calls: [
        {
          caller: null,
          tool: "admin_shown",
          status: 401,
        },
        {
          caller: null,
          tool: "plain_shown",
          status: 401,
        },
        {
          caller: "ada",
          tool: "admin_shown",
          status: 403,
        },
        {
          caller: "ada",
          tool: "admin",
          status: 403,
        },
        {
          caller: "ada",
          tool: "plain_shown",
          status: 200,
        },
        {
          caller: "boss",
          tool: "admin_shown",
          status: 200,
        },
      ],
      malformed: [
        {
          visibleToEveryone: "yes",
        },
        {
          visibleToEveryone: null,
        },
        {
          public: true,
          visibleToEveryone: true,
        },
      ],
    },
    sessions: [
      {
        name: "the first token claims a session without one",
        opener: null,
        requests: [
          {
            caller: null,
            method: "tools/list",
            status: 200,
          },
          {
            caller: "ada",
            method: "tools/call",
            status: 200,
          },
          {
            caller: "ada",
            method: "tools/list",
            status: 200,
          },
          {
            caller: "boss",
            method: "tools/list",
            status: 404,
          },
          {
            caller: null,
            method: "tools/list",
            status: 404,
          },
          {
            caller: null,
            method: "tools/call",
            status: 401,
          },
          {
            caller: "ada",
            method: "tools/call",
            status: 200,
          },
        ],
      },
      {
        name: "a session opened with a token",
        opener: "ada",
        requests: [
          {
            caller: "boss",
            method: "tools/list",
            status: 404,
          },
          {
            caller: null,
            method: "tools/list",
            status: 404,
          },
          {
            caller: null,
            method: "tools/call",
            status: 401,
          },
          {
            caller: "ada",
            method: "tools/list",
            status: 200,
          },
        ],
      },
    ],
    streams: [
      {
        opener: null,
        caller: null,
        method: "GET",
        status: 200,
      },
      {
        opener: null,
        caller: null,
        method: "DELETE",
        status: 204,
      },
      {
        opener: "ada",
        caller: null,
        method: "GET",
        status: 404,
      },
      {
        opener: "ada",
        caller: null,
        method: "DELETE",
        status: 404,
      },
      {
        opener: "ada",
        caller: "boss",
        method: "DELETE",
        status: 404,
      },
    ],
    uris: {
      resources: {
        "https://tools.example/secret": {
          roles: ["admin"],
        },
        "note://vault/secret": {
          roles: ["admin"],
        },
        "file:///docs/admin": {
          roles: ["admin"],
        },
        "http://tools.example/plain": {
          roles: ["admin"],
        },
        "https://[::1]/secret": {
          roles: ["admin"],
        },
        "doc://list": null,
      },
      templates: [
        "doc://{+path}",
        "https://{+rest}",
        "http://{+rest}",
        "note://{+rest}",
        "file://{+rest}",
      ],
      cases: [
        {
          caller: "ada",
          uri: "doc://a%20b",
          status: 200,
        },
        {
          caller: "ada",
          uri: "doc://a%3Ab",
          status: 200,
        },
        {
          caller: "ada",
          uri: "doc://list",
          status: 200,
        },
        {
          caller: "ada",
          uri: "doc://list?page=2",
          status: 403,
        },
        {
          caller: "ada",
          uri: "https://tools.example/other",
          status: 200,
        },
        {
          caller: "boss",
          uri: "https://tools.example/secret",
          status: 200,
        },
        {
          caller: "ada",
          uri: "https://tools.example/secret",
          status: 403,
        },
        {
          caller: "ada",
          uri: "https://tools.example./secret",
          status: 403,
        },
        {
          caller: "ada",
          uri: "https://u@tools.example/secret",
          status: 403,
        },
        {
          caller: "ada",
          uri: "https://tools.example:443/secret",
          status: 403,
        },
        {
          caller: "ada",
          uri: "https://u@tools.example.:443/secret",
          status: 403,
        },
        {
          caller: "ada",
          uri: "https://tools.example:/secret",
          status: 403,
        },
        {
          caller: "ada",
          uri: "https://tools.example:0443/secret",
          status: 403,
        },
        {
          caller: "ada",
          uri: "file://u@/docs/admin",
          status: 403,
        },
        {
          caller: "ada",
          uri: "https://u:pw@tools.example/secret/",
          status: 403,
        },
        {
          caller: "ada",
          uri: "http://tools.example:80/plain",
          status: 403,
        },
        {
          caller: "ada",
          uri: "https://[::1]:443/secret",
          status: 403,
        },
        {
          caller: "ada",
          uri: "https://tools.example:8443/secret",
          status: 200,
        },
        {
          caller: "ada",
          uri: "https://tools.example.org/secret",
          status: 200,
        },
        {
          caller: "ada",
          uri: "note://vault./secret",
          status: 403,
        },
        {
          caller: "ada",
          uri: "note://u@vault/secret",
          status: 403,
        },
        {
          caller: "ada",
          uri: "note://vault/other",
          status: 200,
        },
      ],
    },
    noAnonymousListing: {
      method: "tools/list",
      status: 401,
    },
    addresses: [
      {
        resource: "https://tools.example.com:443/mcp",
        allowed: [],
        host: "tools.example.com",
        origin: "https://tools.example.com",
        status: 204,
      },
      {
        resource: "https://tools.example.com/mcp",
        allowed: [],
        host: "tools.example.com:443",
        origin: "https://tools.example.com:443",
        status: 204,
      },
      {
        resource: "http://localhost:80/mcp",
        allowed: [],
        host: "localhost",
        origin: "http://localhost",
        status: 204,
      },
      {
        resource: "https://tools.example.com/mcp",
        allowed: ["https://app.example.com:443"],
        host: "tools.example.com",
        origin: "https://app.example.com",
        status: 204,
      },
      {
        resource: "https://tools.example.com/mcp",
        allowed: ["http://app.example.com"],
        host: "tools.example.com",
        origin: "http://app.example.com:80",
        status: 204,
      },
      {
        resource: "https://tools.example.com/mcp",
        allowed: ["https://app.example.com:8443"],
        host: "tools.example.com",
        origin: "https://app.example.com",
        status: 403,
      },
      {
        resource: "https://tools.example.com:443/mcp",
        allowed: [],
        host: "other.example.com",
        origin: "https://tools.example.com",
        status: 421,
      },
    ],
  } as unknown as {
    callers: Record<string, { team: string; roles: string[]; scopes: string[] }>;
    visibility: {
      entries: Record<string, Record<string, unknown> | null>;
      lists: { visibleToEveryone: boolean; caller: string | null; names: string[] }[];
      calls: { caller: string | null; name: string; status: number }[];
      malformed: Record<string, unknown>[];
    };
    sessions: {
      name: string;
      opener: string | null;
      requests: { caller: string | null; method: string; status: number }[];
    }[];
    uris: {
      resources: Record<string, Record<string, unknown> | null>;
      templates: string[];
      cases: { caller: string; uri: string; status: number }[];
    };
    streams: {
      opener: string | null;
      caller: string | null;
      method: string;
      status: number;
    }[];
    noAnonymousListing: { method: string; status: number };
    addresses: {
      resource: string;
      allowed: string[];
      host: string;
      origin: string;
      status: number;
    }[];
  };
  const done = async () => ({ content: [] });
  const meta = (value: Record<string, unknown> | null) =>
    value === null ? {} : { _meta: { "com.zitadel/access": value } };
  async function gate(
    made: () => McpServer,
    options: Partial<ZitadelMcpEndpointOptions> = {},
    handler: ConstructorParameters<typeof ZitadelMcpEndpoint>[1] = createMcpHandler(made),
  ) {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      dialect: new ZitadelV4Dialect(),
    });
    const resourceUrl = ZitadelResourceUrl.from(options.resourceUrl ?? url);
    const built = new ZitadelMcpEndpoint(auth, handler, {
      audiences: [ZitadelAudience.from(issuer.clientId)],
      ...options,
      resourceUrl,
    });
    const token = (name: string) => {
      const { team, roles, scopes } = shared.callers[name] as (typeof shared.callers)[string];
      return issuer.token({
        sub: name,
        "urn:zitadel:iam:user:resourceowner:id": team,
        "urn:zitadel:iam:org:project:roles": Object.fromEntries(
          roles.map((role) => [role, { [team]: "x" }]),
        ),
        scope: scopes.join(" "),
      });
    };
    const request = async (
      caller: string | null,
      method: string,
      params: object = {},
      headers: Record<string, string> = {},
    ) =>
      built.fetch(
        new Request(url, {
          method: "POST",
          headers: {
            "content-type": "application/json",
            accept: "application/json, text/event-stream",
            ...(caller !== null && { authorization: `Bearer ${await token(caller)}` }),
            ...headers,
          },
          body: JSON.stringify({ jsonrpc: "2.0", id: 1, method, params }),
        }),
      );
    return { built, request, token };
  }
  const entries = () => {
    const made = new McpServer({ name: "shared", version: "1" });
    for (const [name, value] of Object.entries(shared.visibility.entries)) {
      made.registerTool(name, meta(value), done);
    }
    return made;
  };
  const resources = () => {
    const made = new McpServer({ name: "shared", version: "1" });
    const read = async (uri: URL) => ({ contents: [{ uri: uri.href, text: "x" }] });
    for (const [uri, value] of Object.entries(shared.uris.resources)) {
      made.registerResource(uri, uri, meta(value), read);
    }
    for (const uri of shared.uris.templates) {
      made.registerResource(uri, new ResourceTemplate(uri, { list: undefined }), {}, read);
    }
    return made;
  };
  return { shared, done, meta, gate, entries, resources };
})();

const outgoing = (() => {
  const todos = () => {
    const made = new McpServer({ name: "todos", version: "1" });
    made.registerTool("plain", {}, async () => ({ content: [] }));
    made.registerTool("secret", { _meta: create({ roles: ["admin"] }) }, async () => ({
      content: [],
    }));
    made.registerTool(
      "typed",
      { inputSchema: z.object({ city: z.object({ zip: z.string().optional() }).optional() }) },
      async () => ({ content: [] }),
    );
    made.registerResource(
      "vault",
      "note://vault",
      { _meta: create({ roles: ["admin"] }) },
      async () => ({ contents: [{ uri: "note://vault", text: "v" }] }),
    );
    made.registerResource(
      "note",
      new ResourceTemplate("note://{+path}", { list: undefined }),
      {},
      async (uri) => ({ contents: [{ uri: uri.href, text: "n" }] }),
    );
    return made;
  };
  const initialize = {
    jsonrpc: "2.0",
    id: 1,
    method: "initialize",
    params: {
      protocolVersion: "2025-11-25",
      capabilities: {},
      clientInfo: { name: "c", version: "1" },
    },
  };
  const listing = { jsonrpc: "2.0", id: 2, method: "tools/list", params: {} };
  const session = { "mcp-session-id": "sess-1", "mcp-protocol-version": "2025-11-25" };
  async function gated(
    handler: ConstructorParameters<typeof ZitadelMcpEndpoint>[1],
    options: Partial<ZitadelMcpEndpointOptions> = {},
  ) {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const gate = new ZitadelMcpEndpoint(auth, handler, {
      resourceUrl: ZitadelResourceUrl.from(url),
      audiences: [ZitadelAudience.from(issuer.clientId)],
      ...options,
    });
    const token = await issuer.token({});
    const send = (body?: object, headers: Record<string, string> = {}) =>
      gate.fetch(
        new Request(url, {
          method: body === undefined ? "GET" : "POST",
          headers: {
            "content-type": "application/json",
            accept: "application/json, text/event-stream",
            authorization: `Bearer ${token}`,
            ...headers,
          },
          ...(body !== undefined && { body: JSON.stringify(body) }),
        }),
      );
    return { gate, send };
  }
  async function stateful() {
    const events: { id: string; stream: string; message: object }[] = [];
    const eventStore = {
      storeEvent: async (stream: string, message: object) => {
        const id = `${stream}_${events.length}`;
        events.push({ id, stream, message });
        return id;
      },
      replayEventsAfter: async (
        last: string,
        { send }: { send: (id: string, message: never) => Promise<void> },
      ) => {
        const at = events.findIndex((event) => event.id === last);
        const stream = (events[at] as (typeof events)[number]).stream;
        for (const event of events.slice(at + 1)) {
          if (event.stream === stream && Object.keys(event.message).length > 0) {
            await send(event.id, event.message as never);
          }
        }
        return stream;
      },
    };
    const transport = new WebStandardStreamableHTTPServerTransport({
      sessionIdGenerator: () => "sess-1",
      eventStore: eventStore as never,
    });
    const made = todos();
    await made.connect(transport);
    const gatedServer = await gated({
      fetch: (request, options) => transport.handleRequest(request, options),
    });
    await (await gatedServer.send(initialize)).text();
    return { ...gatedServer, events, made };
  }
  async function first(response: Response): Promise<string> {
    const reader = (response.body as ReadableStream<Uint8Array>).getReader();
    const chunk = await reader.read();
    await reader.cancel();
    return new TextDecoder().decode(chunk.value);
  }
  const sse = (...messages: object[]) =>
    new Response(
      messages
        .map((message) => `event: message\r\ndata: ${JSON.stringify(message)}\r\n\r\n`)
        .join(""),
      { headers: { "content-type": "text/event-stream" } },
    );
  const inner = createMcpHandler(todos);
  // Answers a ping with the whole list of the server, as a reused id can.
  const misrouted: ConstructorParameters<typeof ZitadelMcpEndpoint>[1] = {
    fetch: async (request, options) => {
      if (!(await request.clone().text()).includes('"ping"')) {
        return inner.fetch(request, options);
      }
      const hidden = { name: "secret", _meta: create({ roles: ["admin"] }) };
      const whole = { tools: [{ name: "plain" }, hidden], nextCursor: "secret" };
      const message = { jsonrpc: "2.0", id: 1, result: whole };
      return request.headers.has("x-json") ? Response.json(message) : sse(message);
    },
  };
  const listAnswer = (answer: () => Response) => {
    let listed = false;
    return {
      fetch: async (request: Request, options?: never) => {
        const body = await request.clone().text();
        // The gate reads the rules with its own ids, the client uses 77.
        listed = body.includes('"id":77');
        return listed ? answer() : inner.fetch(request, options);
      },
    } satisfies ConstructorParameters<typeof ZitadelMcpEndpoint>[1];
  };
  const json = (text: string, type = "application/json") =>
    new Response(text, { headers: { "content-type": type } });
  const accented = () => {
    const made = todos();
    for (const uri of ["note://x/a b", "note://x/\u00e9"]) {
      made.registerResource(uri, uri, { _meta: create({ roles: ["admin"] }) }, async () => ({
        contents: [{ uri, text: "v" }],
      }));
    }
    return made;
  };
  // Answers every tool list page with the next cursor, up to `pages` pages.
  const pages = (
    count: number,
    seen: (string | undefined)[] = [],
  ): ConstructorParameters<typeof ZitadelMcpEndpoint>[1] => ({
    fetch: async (request) => {
      const message = (await request.json()) as {
        id: unknown;
        method: string;
        params?: { cursor?: string };
      };
      const fields: Record<string, string> = {
        "tools/list": "tools",
        "prompts/list": "prompts",
        "resources/list": "resources",
        "resources/templates/list": "resourceTemplates",
      };
      const field = fields[message.method];
      if (field === undefined) {
        const whole = { tools: [{ name: "t0" }], nextCursor: "1" };
        return Response.json({ jsonrpc: "2.0", id: message.id, result: whole });
      }
      const at = Number(message.params?.cursor ?? 0);
      if (message.id === 2) {
        seen.push(message.params?.cursor);
      }
      const last = field !== "tools" || at + 1 >= count;
      return Response.json({
        jsonrpc: "2.0",
        id: message.id,
        result: {
          [field]: field === "tools" ? [{ name: `t${at}` }] : [],
          nextCursor: last ? null : String(at + 1),
        },
      });
    },
  });
  const names = async (response: Response) =>
    ((await response.json()) as { result: { tools: { name: string }[] } }).result.tools.map(
      (tool) => tool.name,
    );
  return {
    todos,
    initialize,
    listing,
    session,
    gated,
    stateful,
    first,
    sse,
    inner,
    misrouted,
    listAnswer,
    json,
    accented,
    pages,
    names,
  };
})();

describe("Configuration", () => {
  it.each([
    ["resourceUrl", { resourceUrl: "http://mcp.example.com" as never }],
    ["metadataUrl", { metadataUrl: "https://other.example/x" }],
    ["bodyLimit", { bodyLimit: 1 }],
    ["callers", { callers: [] }],
    ["origins", { origins: ["not an origin"] }],
    ["visibleToEveryone", { visibleToEveryone: "yes" as never }],
  ] as const)("refuses to start with a wrong %s", async (field, options) => {
    await expect(setup(options)).rejects.toThrow(`config_invalid (${field})`);
  });
});

describe("DiscoveryDocumentsAndHosts", () => {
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

  it("refuses another host, and finds no stream for a GET without a token", async () => {
    const { gate, send, message } = await setup();
    expect((await send(message("ping"), undefined, { host: "evil.example" })).status).toBe(421);
    // Without a token a GET reaches the server, which has no stream to give.
    expect((await gate.fetch(new Request(url))).status).toBe(405);
  });

  it.each([
    [url, "mcp.example.com:443", 200],
    ["https://mcp.example.com:443/mcp", "mcp.example.com", 200],
    ["http://localhost:80/mcp", "localhost", 200],
    ["http://[::1]:80/mcp", "[::1]", 200],
    ["http://[::1]/mcp", "[::1]:80", 200],
    [url, "mcp.example.com:80", 421],
    [url, "mcp.example.com:8443", 421],
  ] as const)("serves %s to the host %s with %i", async (resourceUrl, host, status) => {
    const { hard } = bypass;
    const { request } = await hard({ resourceUrl: resourceUrl as never });
    expect((await request("tools/list", {}, undefined, { host })).status).toBe(status);
  });

  it("takes a token for the portless form of an address with the default port", async () => {
    const { hard } = bypass;
    const resourceUrl = ZitadelResourceUrl.from("https://mcp.example.com:443/mcp");
    const { request } = await hard({ resourceUrl, audiences: undefined });
    expect((await request("ping", {}, { aud: url })).status).toBe(200);
  });

  it("keeps the address as the audience of an empty list", async () => {
    const { hard } = bypass;
    const { request } = await hard({ audiences: [] });
    expect((await request("ping", {}, { aud: url })).status).toBe(200);
  });

  it("takes a configured host with the default port", async () => {
    const { hard } = bypass;
    const { request } = await hard({ hosts: ["Other.example:443"] });
    const answer = await request("tools/list", {}, undefined, { host: "other.example" });
    expect(answer.status).toBe(200);
  });
});

describe("Gate", () => {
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
    ["plain", { sub: "s", client_id: "s", sid: undefined, auth_time: undefined }, {}, 403],
    ["plain", { aud: "other" }, {}, 401],
  ] as const)("answers %s with %j and %j by %s", async (name, claims, args, status) => {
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
  ] as const)("refuses %s with %j by an empty body", async (name, claims, status) => {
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

  it("refuses an unknown method that names an entry", async () => {
    const { send, message } = await setup();
    expect((await send(message("tools/run", { name: "plain" }), {})).status).toBe(403);
  });

  it("refuses a batch", async () => {
    const { send, message } = await setup();
    expect((await send([message("ping")])).status).toBe(400);
  });

  it.each([
    ['{"method":"ping","method":"tools/call"}', 400],
    [`{"a":"${"x".repeat(70_000)}"}`, 413],
    ["[]", 400],
  ] as const)("refuses the body %#", async (body, status) => {
    const { send } = await setup({ bodyLimit: 64 * 1024 });
    expect((await send(body)).status).toBe(status);
  });

  it("refuses a token that is bound to a key without a checker", async () => {
    const { call } = proofCalls;
    expect((await call({}, { cnf: { jkt: "x" } })).status).toBe(401);
  });

  it("asks every checker", async () => {
    const { call } = proofCalls;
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

  it("answers from a handler that rejects the 2025 protocol", async () => {
    const { made, hard } = bypass;
    const { request } = await hard({}, createMcpHandler(made, { legacy: "reject" }));
    // The call itself is in the old form, so the SDK refuses it, and not the gate.
    expect((await request("tools/call", { name: "plain" }, {})).status).not.toBe(503);
  });

  it.each([
    [
      "a v4 token without an active team",
      { verifier: undefined },
      { "urn:zitadel:iam:org:project:roles": { admin: { t: "x" } } },
    ],
    [
      "a nextgen token without a team",
      {
        verifier: {
          verify: (token: ZitadelAccessToken) =>
            Promise.resolve(
              new ZitadelV5Dialect().principal({ sub: "u", sid: "s", roles: ["admin"] }, token),
            ),
        },
      },
      {},
    ],
  ] as const)("gives the tool no roles for %s", async (_name, options, claims) => {
    const { hard } = bypass;
    const seen: unknown[] = [];
    const { request } = await hard(options, {
      fetch: async (_request, given) => {
        seen.push(given?.authInfo?.extra.roles);
        return Response.json({});
      },
    });
    await request("ping", {}, claims);
    expect(seen).toEqual([[]]);
  });

  it("refuses a bound token when no checker binds keys", async () => {
    const { hard } = bypass;
    const { request } = await hard({ proofs: [{ check: async () => new Headers() }] });
    expect((await request("tools/call", { name: "plain" }, { cnf: null })).status).toBe(401);
  });

  it("returns only a principal that the gate wrote", async () => {
    const principal = new ZitadelPrincipal({ kind: "user", id: "u" as never });
    expect(caller({ http: { authInfo: { extra: { principal } } } })).toBe(principal);
    expect(caller({ http: { authInfo: { extra: { principal: { id: "u" } } } } })).toBeUndefined();
    expect(caller({})).toBeUndefined();
  });
});

describe("AResourceAddressMustBeInNormalForm", () => {
  it("applies every rule of both forms of a URI", async () => {
    const { send, message } = await setup();
    const response = await send(message("resources/read", { uri: "todo://arch\tive" }), {});
    expect(response.status).toBe(403);
  });

  it.each(["https://files.example/public/../secret", "https://files.example/public/%2e%2e/secret"])(
    "refuses a URI that is not written as it is served, %s",
    async (uri) => {
      const { hard } = bypass;
      const { request } = await hard();
      expect((await request("resources/read", { uri }, {})).status).toBe(403);
      expect((await request("resources/subscribe", { uri }, {})).status).toBe(403);
    },
  );
});

describe("TheRulesAreReadOnceAndAgainAfterAChange", () => {
  it("lists the rules as the caller when they differ per caller", async () => {
    const seen: (string | undefined)[] = [];
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const handler = createMcpHandler(server);
    const gate = new ZitadelMcpEndpoint(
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

  it("reads the rules again after list_changed, also across chunks", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    let lists = 0;
    let announce = false;
    const gate = new ZitadelMcpEndpoint(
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

describe("SubscriptionsAndCallersWithoutAToken", () => {
  it.each([
    [["todo://archive"], 403],
    [["nothing://x"], 403],
    [[1], 400],
  ] as const)("applies the rule of each resource in %j", async (uris, status) => {
    const { listen } = subscriptions;
    const { send } = await setup();
    expect((await send(listen(uris), {})).status).toBe(status);
  });
});

describe("MCPVectors", () => {
  it.each(mcpVectors.file.cases)("$name", async (one) => {
    const { gate } = mcpVectors;
    const send = await gate();
    const body = one.requestBase64
      ? Buffer.from(one.requestBase64, "base64")
      : (one.request ?? JSON.stringify(one.body));
    const response = await send({ caller: one.caller, body });
    expect(response.status).toBe(one.status);
    const answer = (await response.text()) + response.headers.get("www-authenticate");
    expect(answer).toContain(one.contains ?? "");
  });

  it.each(
    mcpVectors.file.malformedRules.map((value, index) => [JSON.stringify(value), index] as const),
  )("answers the broken rule %s with 500", async (_text, index) => {
    const { gate } = mcpVectors;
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
  });
});

describe("SharedSessionVectors", () => {
  it.each(sharedVectors.shared.sessions)("keeps $name", async ({ opener, requests }) => {
    const { gate, entries } = sharedVectors;
    const { request } = await gate(
      entries,
      {},
      {
        fetch: async (one, options) => {
          const answer = await createMcpHandler(entries).fetch(one, options);
          const headers = new Headers(answer.headers);
          if (!one.headers.has("mcp-session-id")) {
            headers.set("mcp-session-id", "s1");
          }
          return new Response(answer.body, { status: answer.status, headers });
        },
      },
    );
    await (await request(opener, "tools/list")).text();
    const statuses: number[] = [];
    for (const { caller, method } of requests) {
      const params = method === "tools/call" ? { name: "plain" } : {};
      const answer = await request(caller, method, params, { "mcp-session-id": "s1" });
      await answer.text();
      statuses.push(answer.status);
    }
    expect(statuses).toEqual(requests.map((one) => one.status));
  });
});

describe("SharedURIVectors", () => {
  it.each(sharedVectors.shared.uris.cases)(
    "answers $caller that reads $uri with $status",
    async ({ caller, uri, status }) => {
      const { gate, resources } = sharedVectors;
      const { request } = await gate(resources);
      expect((await request(caller, "resources/read", { uri })).status).toBe(status);
    },
  );
});

describe("SharedAddressVectors", () => {
  it.each(sharedVectors.shared.addresses)(
    "answers the preflight of $origin at $host for $resource with $status",
    async ({ resource, allowed, host, origin, status }) => {
      const { gate, entries } = sharedVectors;
      const { built } = await gate(entries, {
        resourceUrl: resource as never,
        origins: allowed,
      });
      const answer = await built.fetch(
        new Request(resource, {
          method: "OPTIONS",
          headers: { host, origin, "access-control-request-method": "POST" },
        }),
      );
      expect(answer.status).toBe(status);
    },
  );
});

describe("ATemplateDoesNotBypassTheRuleOfAResource", () => {
  it.each(["note://payroll?x", "note://payroll#x"])(
    "applies the rule of the template that the SDK matches to %s",
    async (uri) => {
      const { hard } = bypass;
      const { request } = await hard();
      expect((await request("resources/read", { uri })).status).toBe(401);
      expect((await request("resources/read", { uri }, {})).status).toBe(403);
    },
  );

  it.each([
    "https://files.example./admin",
    "https://user@files.example/admin",
    "https://user:pw@files.example/admin",
    "https://files.example:443/admin",
    "https://u%2Fx@files.example.:443/admin",
    "note://files.example./admin",
    "note://user@files.example/admin",
    "note://user:pw@files.example./admin",
  ])("does not let %s step around the rule of one resource", async (uri) => {
    const { hard, exact } = bypass;
    const { request } = await hard({}, createMcpHandler(exact));
    for (const method of ["resources/read", "resources/subscribe"]) {
      expect((await request(method, { uri })).status).toBe(401);
      expect((await request(method, { uri }, {})).status).toBe(403);
    }
  });

  it.each([
    "https://other.example./admin",
    "https://user@files.example/open",
    "note://other.example/admin",
  ])("still serves %s by the template", async (uri) => {
    const { hard, exact } = bypass;
    const { request } = await hard({}, createMcpHandler(exact));
    expect((await request("resources/read", { uri })).status).toBe(200);
  });

  it.each([
    "note://vault",
    "note://va\nult",
    "note://vault?x",
    "note://vault/",
    "note://vault//",
    "note://vault#x",
    "note://x/../vault",
    "note://vault/.",
    "note:////vault",
    "note://a//b",
    "note://%76ault",
    "note://./vault",
    "note://../vault",
    "note://%2E/vault",
    "NOTE://vault",
  ])("does not read the admin resource as %j", async (uri) => {
    const { todos, gated } = outgoing;
    const { send } = await gated(createMcpHandler(todos));
    const read = { jsonrpc: "2.0", id: 1, method: "resources/read", params: { uri } };
    expect((await send(read)).status).toBe(403);
  });

  it("reads another resource of the template", async () => {
    const { todos, gated } = outgoing;
    const { send } = await gated(createMcpHandler(todos));
    const params = { uri: "note://shelf/1?page=2" };
    const read = { jsonrpc: "2.0", id: 1, method: "resources/read", params };
    expect((await send(read)).status).toBe(200);
  });

  it.each(["note://x/a%20b", "note://x/%C3%A9", "note://x/%c3%a9"])(
    "does not read an admin resource by the encoded address %s",
    async (uri) => {
      const { gated, accented } = outgoing;
      const { send } = await gated(createMcpHandler(accented));
      const read = { jsonrpc: "2.0", id: 1, method: "resources/read", params: { uri } };
      expect((await send(read)).status).toBe(403);
    },
  );
});

describe("TheNamedEntryIsTheOneThatIsChecked", () => {
  it("does not let params.ref replace the named entry", async () => {
    const { hard } = bypass;
    const { request } = await hard();
    const ref = { type: "ref/prompt", name: "ask" };
    expect((await request("tools/call", { name: "admin", ref }, {})).status).toBe(403);
    expect((await request("resources/read", { uri: "note://x", ref }, {})).status).toBe(403);
  });

  it.each([{ City: {} }, { city: { ZIP: "1" } }])(
    "refuses arguments in another letter case %j",
    async (args) => {
      const { todos, gated } = outgoing;
      const { send } = await gated(createMcpHandler(todos));
      const params = { name: "typed", arguments: args };
      const call = { jsonrpc: "2.0", id: 1, method: "tools/call", params };
      expect((await send(call)).status).toBe(400);
    },
  );

  it("refuses another letter case of the team argument of a public tool", async () => {
    const { call } = await setup();
    expect((await call("open", undefined, { Team_Id: "acme" })).status).toBe(400);
  });
});

describe("SubscriptionsOfOneCallAreLimited", () => {
  it("accepts 19 resource subscriptions of one call", async () => {
    const { hard, exact, listen } = bypass;
    const { request } = await hard({}, createMcpHandler(exact));
    const response = await request("subscriptions/listen", listen(19), {});
    expect(response.status).toBe(200);
    await response.body?.cancel();
  });

  it("refuses 20 resource subscriptions of one call", async () => {
    const { hard, exact, listen } = bypass;
    const { request } = await hard({}, createMcpHandler(exact));
    expect((await request("subscriptions/listen", listen(20), {})).status).toBe(400);
  });
});

describe("AnotherSiteIsRefused", () => {
  it.each(["https://evil.example", "null", "http://mcp.example.com"])(
    "refuses the origin %s",
    async (origin) => {
      const { hard } = bypass;
      const { request } = await hard();
      expect((await request("tools/list", {}, undefined, { origin })).status).toBe(403);
    },
  );

  it("takes its own origin and the configured ones", async () => {
    const { hard } = bypass;
    const own = await hard();
    const origin = "https://mcp.example.com";
    expect((await own.request("tools/list", {}, undefined, { origin })).status).toBe(200);
    const other = await hard({ origins: ["https://app.example"] });
    for (const one of ["https://app.example", origin]) {
      const answer = await other.request("tools/list", {}, undefined, { origin: one });
      expect(answer.status).toBe(200);
      expect(answer.headers.get("access-control-allow-origin")).toBe(one);
    }
  });

  it.each([
    [["https://app.example:443"], "https://app.example"],
    [["https://app.example"], "https://app.example:443"],
    [["http://app.example:80"], "http://app.example"],
    [[], "https://mcp.example.com:443"],
  ] as const)("takes with origins %j the origin %s", async (origins, origin) => {
    const { hard } = bypass;
    const { request } = await hard({ origins });
    const answer = await request("tools/list", {}, undefined, { origin });
    expect(answer.status).toBe(200);
    expect(answer.headers.get("access-control-allow-origin")).toBe(origin);
  });

  it.each([
    "https://mcp.example.com:8443",
    "https://user@mcp.example.com",
    "https://mcp.example.com/path",
    "https://mcp.example.com/",
  ])("refuses the other spelling %s of its origin", async (origin) => {
    const { hard } = bypass;
    const { request } = await hard();
    expect((await request("tools/list", {}, undefined, { origin })).status).toBe(403);
  });

  it("allows the parameter headers that the browser asks for, and no others", async () => {
    const { hard } = bypass;
    const { gate } = await hard();
    const answer = await gate.fetch(
      new Request(url, {
        method: "OPTIONS",
        headers: {
          origin: "https://mcp.example.com",
          "access-control-request-method": "POST",
          "access-control-request-headers":
            "content-type, mcp-param-region, x-evil, Mcp-Param-Tenant-Id, mcp-param-, mcp-param-a b",
        },
      }),
    );
    expect(answer.headers.get("access-control-allow-headers")).toBe(
      "Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, " +
        "Mcp-Protocol-Version, Mcp-Method, Mcp-Name, mcp-param-region, Mcp-Param-Tenant-Id",
    );
  });

  it("answers the preflight of an allowed origin itself, without a token", async () => {
    const { hard } = bypass;
    const seen: string[] = [];
    const { gate } = await hard(
      {},
      {
        fetch: async (request) => {
          seen.push(request.method);
          return new Response(null);
        },
      },
    );
    const preflight = (origin: string) =>
      gate.fetch(
        new Request(url, {
          method: "OPTIONS",
          headers: { origin, "access-control-request-method": "POST" },
        }),
      );
    const answer = await preflight("https://mcp.example.com");
    expect(answer.status).toBe(204);
    expect(Object.fromEntries(answer.headers)).toEqual({
      "access-control-allow-origin": "https://mcp.example.com",
      "access-control-allow-methods": "GET, POST, DELETE",
      "access-control-allow-headers":
        "Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, " +
        "Mcp-Protocol-Version, Mcp-Method, Mcp-Name",
      "access-control-expose-headers": "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce",
      "access-control-max-age": "600",
      vary: "Origin",
    });
    expect((await preflight("https://evil.example")).status).toBe(403);
    expect(seen).toEqual([]);
  });

  it.each([
    ["tools/list", 200],
    ["logging/setLevel", 401],
  ] as const)(
    "lets a browser of an allowed origin read the answer of %s",
    async (method, status) => {
      const { hard } = bypass;
      const { request } = await hard({ origins: ["https://app.example"] });
      const response = await request(method, {}, undefined, { origin: "https://app.example" });
      expect(response.status).toBe(status);
      expect(response.headers.get("access-control-allow-origin")).toBe("https://app.example");
      expect(response.headers.get("access-control-expose-headers")).toBe(
        "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce",
      );
      expect(response.headers.get("vary")).toContain("Origin");
    },
  );
});

describe("TheChallengeNamesTheScopes", () => {
  it.each([
    ["logging/setLevel", {}, undefined],
    ["tools/call", { name: "plain" }, undefined],
    ["tools/call", { name: "scoped" }, undefined],
    ["tools/call", { name: "plain" }, { aud: "other" }],
  ] as const)("names the scopes in the 401 of %s %j %j", async (method, params, claims) => {
    const { hard } = bypass;
    const { request } = await hard({ scopes: [ZitadelScope.from("mcp")] });
    const response = await request(method, params, claims);
    expect(response.status).toBe(401);
    expect(response.headers.get("www-authenticate")).toMatch(/scope="mcp[ "]/);
  });

  it.each([
    ["logging/setLevel", {}],
    ["tools/call", { name: "plain" }],
    ["tools/call", { name: "plain" }, { aud: "other" }],
  ] as [string, object, Record<string, unknown>?][])(
    "names the scopes of the rules in the 401 of %s %j %j",
    async (method, params, claims) => {
      const { hard } = bypass;
      const { request } = await hard();
      const response = await request(method, params, claims);
      expect(response.status).toBe(401);
      expect(response.headers.get("www-authenticate")).toContain('scope="todos:delete"');
    },
  );
});

describe("ASessionBelongsToOneCaller", () => {
  it("refuses a session when the cache fails", async () => {
    const issuer = await ZitadelFakeIssuer.create();
    const cache = new ZitadelMemoryCache();
    const fail = () => Promise.reject(new Error("down"));
    const auth = new ZitadelAuth(issuer.config(), {
      fetch: issuer.fetch,
      clock: issuer.clock,
      cache: {
        get: (key, options) => (key.includes("session") ? fail() : cache.get(key, options)),
        put: (key, value, life, options) =>
          key.includes("session") ? fail() : cache.put(key, value, life, options),
        addIfAbsent: (key, life, options) => cache.addIfAbsent(key, life, options),
        addWithinLimit: (key, life, quota, options) =>
          cache.addWithinLimit(key, life, quota, options),
      },
    });
    const gate = new ZitadelMcpEndpoint(
      auth,
      { fetch: async () => new Response(null, { headers: { "mcp-session-id": "s1" } }) },
      { resourceUrl: url as never, audiences: [issuer.clientId as never] },
    );
    const authorization = `Bearer ${await issuer.token({})}`;
    const get = async (headers: Record<string, string>) =>
      (await gate.fetch(new Request(url, { headers: { authorization, ...headers } }))).status;
    await expect(get({})).resolves.toBe(503);
    await expect(get({ "mcp-session-id": "s1" })).resolves.toBe(503);
  });

  it.each(["GET", "DELETE"])("gives a session to its user only, for %s", async (method) => {
    const { hard, sessionful } = bypass;
    const { issuer, gate, request } = await hard({}, sessionful);
    await request("initialize", {}, { sub: "alice" });
    const use = async (claims?: Record<string, unknown>, id = "s1") =>
      (
        await gate.fetch(
          new Request(url, {
            method,
            headers: {
              "mcp-session-id": id,
              ...(claims && { authorization: `Bearer ${await issuer.token(claims)}` }),
            },
          }),
        )
      ).status;
    await expect(use({ sub: "alice" })).resolves.toBe(200);
    await expect(use({ sub: "bob" })).resolves.toBe(404);
    await expect(use({ sub: "alice" }, "other")).resolves.toBe(404);
    await expect(use()).resolves.toBe(404);
  });

  it("hides the session of a user from a caller without a token", async () => {
    const { hard, sessionful, session } = bypass;
    const { request } = await hard({}, sessionful);
    await request("initialize", {}, { sub: "alice" });
    expect((await request("ping", {}, undefined, session)).status).toBe(404);
  });

  it("answers a temporary failure of the decider during a claim, not with an anonymous session", async () => {
    const failing = new FailsOnce();
    const { hard, sessionful, session } = bypass;
    const { request } = await hard(
      { scopes: [ZitadelScope.from("todos:read")] },
      sessionful,
      failing,
    );
    await request("initialize");
    expect((await request("ping", {}, { sub: "alice" }, session)).status).toBe(503);
  });

  it("keeps a session without a token for callers without one", async () => {
    const { hard, sessionful, session } = bypass;
    const { request } = await hard({}, sessionful);
    expect((await request("initialize")).status).toBe(200);
    expect((await request("ping", {}, undefined, session)).status).toBe(200);
  });

  it("gives a session without a token to the first caller with one", async () => {
    const { hard, sessionful, session } = bypass;
    const { request } = await hard({}, sessionful);
    await request("initialize");
    const use = async (claims?: Record<string, unknown>) =>
      (await request("ping", {}, claims, session)).status;
    await expect(use({ sub: "alice" })).resolves.toBe(200);
    await expect(use({ sub: "bob" })).resolves.toBe(404);
    await expect(use()).resolves.toBe(404);
    await expect(use({ sub: "alice" })).resolves.toBe(200);
  });

  it("refuses a session to a token with other scopes than the one that opened it", async () => {
    const { hard, sessionful, session } = bypass;
    const { request } = await hard({}, sessionful);
    await request("initialize", {}, { sub: "alice", scope: "todos:read" });
    const use = async (scope: string) =>
      (await request("ping", {}, { sub: "alice", scope }, session)).status;
    await expect(use("todos:read")).resolves.toBe(200);
    await expect(use("todos:write")).resolves.toBe(404);
  });

  it.each([[{ sub: "alice" }], [undefined]])(
    "gives a session opened by %o to one client of the user only",
    async (opener) => {
      const { hard, sessionful, session } = bypass;
      const { request } = await hard({}, sessionful);
      await request("initialize", {}, opener && { ...opener, client_id: "first" });
      const use = async (client: string) =>
        (await request("ping", {}, { sub: "alice", client_id: client }, session)).status;
      await expect(use("first")).resolves.toBe(200);
      await expect(use("second")).resolves.toBe(404);
      await expect(use("first")).resolves.toBe(200);
    },
  );

  it("gives it to only one of two callers at the same time", async () => {
    const { hard, sessionful, session } = bypass;
    const { request } = await hard({}, sessionful);
    await request("initialize");
    const answers = await Promise.all(
      ["alice", "bob"].map((sub) => request("ping", {}, { sub }, session)),
    );
    expect(answers.map((one) => one.status).sort()).toEqual([200, 404]);
  });

  it("keeps the claim against a caller without a token at the same time", async () => {
    const { hard, sessionful, session } = bypass;
    const { request } = await hard({}, sessionful);
    await request("initialize");
    await Promise.all([
      request("ping", {}, { sub: "alice" }, session),
      request("ping", {}, undefined, session),
    ]);
    expect((await request("ping", {}, undefined, session)).status).toBe(404);
    expect((await request("ping", {}, { sub: "alice" }, session)).status).toBe(200);
  });

  it("does not give it to a caller that the gate refuses", async () => {
    const { hard, sessionful, session } = bypass;
    const { request } = await hard({}, sessionful);
    await request("initialize");
    const machine = { sub: "s", client_id: "s", sid: undefined, auth_time: undefined };
    expect((await request("ping", {}, machine, session)).status).toBe(403);
    expect((await request("ping", {}, undefined, session)).status).toBe(200);
  });

  it("never reads the rules in a session that the caller does not own", async () => {
    const { gated } = outgoing;
    const used: (string | null)[] = [];
    const { send } = await gated({
      fetch: async (request) => {
        used.push(request.headers.get("mcp-session-id"));
        return new Response(null, { status: 400 });
      },
    });
    const call = { jsonrpc: "2.0", id: 3, method: "tools/call", params: { name: "plain" } };
    await send(call, { "mcp-session-id": "of-another" });
    expect(used).not.toContain("of-another");
  });

  it("answers 404 for a session that a stateful transport does not know", async () => {
    const { session, stateful } = outgoing;
    const { send } = await stateful();
    const call = { jsonrpc: "2.0", id: 3, method: "tools/call", params: { name: "plain" } };
    expect((await send(call, { ...session, "mcp-session-id": "expired" })).status).toBe(404);
  });
});

describe("ARoleRuleNeedsAnActiveTeam", () => {
  it("refuses a role rule when the caller has no active team", async () => {
    const { hard } = bypass;
    // A nextgen token without a team claim has roles that belong to no team.
    const verifier = {
      verify: (token: ZitadelAccessToken) =>
        Promise.resolve(
          new ZitadelV5Dialect().principal({ sub: "u", sid: "s", roles: ["admin"] }, token),
        ),
    };
    const { request } = await hard({ verifier });
    const claims = {};
    expect((await request("tools/call", { name: "admin" }, claims)).status).toBe(403);
  });
});

describe("AStatefulSessionWorksWithTheSDKClient", () => {
  it("answers a call through a stateful transport", async () => {
    const { session, stateful } = outgoing;
    const { send } = await stateful();
    const call = { jsonrpc: "2.0", id: 3, method: "tools/call", params: { name: "plain" } };
    const answer = await send(call, session);
    expect(answer.status).toBe(200);
    await expect(answer.text()).resolves.toContain('"content":[]');
  });
});

describe("AClientThatLogsInAfterConnectingKeepsItsSession", () => {
  it("lets a client log in without a new session of the SDK transport", async () => {
    const { made, hard, session } = bypass;
    // lets a client log in without a new session of the SDK transport
    {
      const transport = new WebStandardStreamableHTTPServerTransport({
        sessionIdGenerator: () => "s1",
      });
      await made().connect(transport);
      const { request } = await hard(
        {},
        { fetch: (one, options) => transport.handleRequest(one, options) },
      );
      const params = {
        protocolVersion: "2025-11-25",
        capabilities: {},
        clientInfo: { name: "c", version: "1" },
      };
      await (await request("initialize", params)).text();
      const call = async (claims?: Record<string, unknown>) =>
        request("tools/call", { name: "plain" }, claims, {
          ...session,
          "mcp-protocol-version": "2025-11-25",
        });
      expect((await call()).status).toBe(401);
      await expect((await call({ sub: "alice" })).text()).resolves.toContain("plain");
      expect((await call({ sub: "bob" })).status).toBe(404);
    }
  });
});

describe("ACallerWithoutATokenReadsAndEndsItsSession", () => {
  const { shared, gate, entries } = sharedVectors;

  it.each(shared.streams)(
    "answers $method of $caller on a session of $opener with $status",
    async ({ opener, caller, method, status }) => {
      const transport = new WebStandardStreamableHTTPServerTransport({
        sessionIdGenerator: () => "s1",
      });
      await entries().connect(transport);
      const { built, request, token } = await gate(
        entries,
        {},
        { fetch: (one, options) => transport.handleRequest(one, options) },
      );
      const opened = await request(opener, "initialize", {
        protocolVersion: "2025-06-18",
        capabilities: {},
        clientInfo: { name: "c", version: "1" },
      });
      await opened.text();
      const answer = await built.fetch(
        new Request(url, {
          method,
          headers: {
            accept: "text/event-stream",
            "mcp-session-id": "s1",
            "mcp-protocol-version": "2025-06-18",
            ...(caller !== null && { authorization: `Bearer ${await token(caller)}` }),
          },
        }),
      );
      // The transport of this SDK ends a session with 200, that of Go with 204.
      expect([method, caller, answer.status]).toEqual([
        method,
        caller,
        status === 204 ? 200 : status,
      ]);
      await answer.body?.cancel();
    },
  );
});

describe("SharedNoAnonymousListingVectors", () => {
  const { shared, gate, entries } = sharedVectors;

  it("refuses a list without a token", async () => {
    const { request } = await gate(entries, { anonymousListing: false });
    const { method, status } = shared.noAnonymousListing;
    expect((await request(null, method)).status).toBe(status);
  });
});

describe("ASessionKeepsTheRulesOfItsServer", () => {
  it("keeps the rules when a later request asks for another server", async () => {
    // A session keeps the server that it was opened on, also when a later
    // request asks for another one.
    const build = (value: Record<string, unknown>) => () => {
      const made = new McpServer({ name: "x", version: "1" });
      made.registerTool("do", { _meta: value }, async () => ({ content: [] }));
      return made;
    };
    const strict = createMcpHandler(build(create({ roles: ["admin"] })));
    const open = createMcpHandler(build(create({ public: true })));
    const sessions = new Map<string, typeof strict>();
    const { hard } = bypass;
    const { request } = await hard(
      {},
      {
        fetch: async (one, options) => {
          const id = one.headers.get("mcp-session-id");
          const chosen =
            id === null ? (one.headers.has("x-open") ? open : strict) : sessions.get(id);
          if (chosen === undefined) {
            return new Response(null, { status: 404 });
          }
          const answer = await chosen.fetch(one, options);
          if (
            id !== null ||
            !(
              await one
                .clone()
                .text()
                .catch(() => "")
            ).includes("initialize")
          ) {
            return answer;
          }
          sessions.set("s1", chosen);
          const headers = new Headers(answer.headers);
          headers.set("mcp-session-id", "s1");
          return new Response(answer.body, { status: answer.status, headers });
        },
      },
    );
    const params = {
      protocolVersion: "2025-06-18",
      capabilities: {},
      clientInfo: { name: "c", version: "1" },
    };
    await (await request("initialize", params, {})).text();
    const call = async (session: string) =>
      (
        await request(
          "tools/call",
          { name: "do" },
          {},
          { "mcp-session-id": session, "mcp-protocol-version": "2025-06-18", "x-open": "1" },
        )
      ).status;
    await expect(call("s1")).resolves.toBe(403);
    await expect(call("unknown")).resolves.toBe(404);
  });
});

describe("ASpanCarriesTheReasonOfARefusal", () => {
  it("publishes the code of a refused call", async () => {
    // Runtimes without diagnostics channels publish no spans.
    const channels = diagnostics();
    if (channels === undefined) {
      return;
    }
    const codes: unknown[] = [];
    const handlers = {
      start: () => {},
      end: () => {},
      asyncStart: () => {},
      asyncEnd: () => {},
      error: (context: unknown) => {
        codes.push((context as { error: { code: string } }).error.code);
      },
    };
    const channel = channels.tracingChannel(ZitadelAttributes.spanMcpCall);
    channel.subscribe(handlers);
    try {
      const { issuer, gate, send, message } = await setup();
      const body = message("tools/call", { name: "strong", arguments: {} });
      await send(body, {});
      const token = await issuer.token({});
      await gate.fetch(
        new Request(url, {
          method: "POST",
          headers: { authorization: `Bearer ${token}x` },
          body: JSON.stringify(body),
        }),
      );
      await send(body);
      expect(codes).toEqual(["assurance_required", "token_invalid", "login_required"]);
    } finally {
      channel.unsubscribe(handlers);
    }
  });
});

describe("AnEntryOfANewKindIsFoundAfterTheFirstRead", () => {
  it("reads the rules again for an entry that it does not know", async () => {
    let late = false;
    const { hard } = bypass;
    const { request } = await hard(
      {},
      createMcpHandler(() => {
        const made = new McpServer({ name: "x", version: "1" });
        made.registerTool("plain", {}, async () => ({ content: [] }));
        if (late) {
          made.registerPrompt("late", {}, async () => ({ messages: [] }));
        }
        return made;
      }),
    );
    expect((await request("tools/call", { name: "plain" }, {})).status).toBe(200);
    late = true;
    const answer = await request("prompts/get", { name: "late" }, {});
    expect(answer.status).toBe(200);
    await expect(answer.text()).resolves.toContain('"messages":[]');
  });

  it("reads the rules for unknown entries at most once a second", async () => {
    let lists = 0;
    const handler = createMcpHandler(() => new McpServer({ name: "x", version: "1" }));
    const { hard } = bypass;
    const { request, issuer } = await hard(
      {},
      {
        fetch: async (one, options) => {
          lists += 1;
          return handler.fetch(one, options);
        },
      },
    );
    const call = () => request("tools/call", { name: "gone" }, {});
    await call();
    const first = lists;
    await call();
    await call();
    expect(lists).toBe(first);
    issuer.clock.advance(1);
    await call();
    expect(lists).toBeGreaterThan(first);
  });
});

describe("SessionsWithoutATokenAreBounded", () => {
  it("closes the least recently used one for one more than 1000", async () => {
    let made = 0;
    const closed: (string | null)[] = [];
    const { hard } = bypass;
    const { request, issuer } = await hard(
      {},
      {
        fetch: async (one) => {
          if (one.method === "DELETE") {
            closed.push(one.headers.get("mcp-session-id"));
            return new Response(null);
          }
          return new Response(null, {
            headers: { "mcp-session-id": one.headers.get("mcp-session-id") ?? `s${++made}` },
          });
        },
      },
    );
    const open = async (count: number) => {
      for (let index = 0; index < count; index++) {
        expect((await request("initialize")).status).toBe(200);
      }
    };
    const use = (session: string) =>
      request("ping", {}, undefined, { "mcp-session-id": session }).then((one) => one.status);
    await open(1000);
    issuer.clock.advance(1);
    expect(await use("s1")).toBe(200);
    await open(1);
    expect(closed).toEqual(["s2"]);
    expect([await use("s2"), await use("s1"), await use("s1001")]).toEqual([404, 200, 200]);
  }, 60000);
});

describe("AClaimedSessionClosesItsAnonymousStream", () => {
  const { gate, entries } = sharedVectors;

  async function listening() {
    const transport = new WebStandardStreamableHTTPServerTransport({
      sessionIdGenerator: () => "s1",
    });
    await entries().connect(transport);
    const { built, request, token } = await gate(
      entries,
      {},
      { fetch: (one, options) => transport.handleRequest(one, options) },
    );
    const opened = await request(null, "initialize", {
      protocolVersion: "2025-06-18",
      capabilities: {},
      clientInfo: { name: "c", version: "1" },
    });
    await opened.text();
    const headers = { "mcp-session-id": "s1", "mcp-protocol-version": "2025-06-18" };
    const stream = await built.fetch(
      new Request(url, { headers: { ...headers, accept: "text/event-stream" } }),
    );
    const reader = (stream.body as ReadableStream<Uint8Array>).getReader();
    let ended = false;
    const read = reader.read().then((chunk) => {
      ended = chunk.done;
      return chunk;
    });
    const send = async (caller: string | null) => {
      const answer = await built.fetch(
        new Request(url, {
          method: "POST",
          headers: {
            ...headers,
            accept: "application/json, text/event-stream",
            "content-type": "application/json",
            ...(caller !== null && { authorization: `Bearer ${await token(caller)}` }),
          },
          body: JSON.stringify({ jsonrpc: "2.0", id: 2, method: "ping" }),
        }),
      );
      await answer.text();
      await new Promise((resolve) => setTimeout(resolve, 0));
    };
    const open = async (caller: string) =>
      built.fetch(
        new Request(url, {
          headers: {
            ...headers,
            accept: "text/event-stream",
            authorization: `Bearer ${await token(caller)}`,
          },
        }),
      );
    return { reader, read, send, open, ended: () => ended };
  }

  it("ends the stream when a caller with a token takes the session", async () => {
    const { read, send } = await listening();
    await send("ada");
    await expect(read).resolves.toEqual({ done: true, value: undefined });
  });

  it("leaves the place of the stream free for the owner", async () => {
    const { send, open } = await listening();
    await send("ada");
    const owned = await open("ada");
    expect(owned.status).toBe(200);
    await owned.body?.cancel();
  });

  it("keeps the stream open for a request without a token", async () => {
    const { reader, send, ended } = await listening();
    await send(null);
    expect(ended()).toBe(false);
    await reader.cancel();
  });
});

// A gate with one entry that needs DPoP, a plain one and a public one.
async function dpopGate(
  checker: Omit<ConstructorParameters<typeof ZitadelDPoPChecker>[1], "clock"> | false,
  options: Partial<ZitadelMcpEndpointOptions> = {},
) {
  const made = () => {
    const server = new McpServer({ name: "billing", version: "1" });
    const tool = (name: string, meta?: Record<string, unknown>) =>
      server.registerTool(name, { ...(meta && { _meta: meta }) }, async (context) => ({
        content: [{ type: "text" as const, text: `caller=${caller(context)?.id ?? "anonymous"}` }],
      }));
    tool("pay", create({ proof: "dpop", scopes: ["pay"] }));
    tool("proof", create({ proof: "dpop" }));
    tool("plain");
    tool("open", create({ public: true }));
    return server;
  };
  const issuer = await ZitadelFakeIssuer.create();
  const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
  const proofs = checker
    ? [
        new ZitadelDPoPChecker(
          new ZitadelReplayGuard(new ZitadelMemoryCache({ clock: issuer.clock })),
          { clock: issuer.clock, ...checker },
        ),
      ]
    : [];
  const gate = new ZitadelMcpEndpoint(auth, createMcpHandler(made), {
    resourceUrl: ZitadelResourceUrl.from(url),
    audiences: [ZitadelAudience.from(issuer.clientId)],
    proofs,
    ...options,
  });
  const sender = new ZitadelDPoPSender(await fakeSigner(), { clock: issuer.clock });
  const bound = await issuer.token({ cnf: { jkt: await sender.thumbprint() } });
  const bearer = await issuer.token({ sub: "bob" });
  const call = async (
    scheme: string,
    token: string,
    name: string,
    origin = url,
    nonce?: string,
  ) => {
    const request = new Request(origin, {
      method: "POST",
      headers: {
        "content-type": "application/json",
        accept: "application/json, text/event-stream",
        ...(scheme === "Bearer" && { authorization: `Bearer ${token}` }),
      },
      body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/call", params: { name } }),
    });
    if (scheme === "DPoP") {
      const signed = await sender.prove(
        new Request(url, { method: "POST" }),
        ZitadelAccessToken.from(token),
        nonce,
      );
      request.headers.set("authorization", `DPoP ${token}`);
      request.headers.set("dpop", signed.headers.get("dpop") as string);
    }
    const response = await gate.fetch(request);
    return {
      status: response.status,
      headers: response.headers,
      says: `${response.headers.get("www-authenticate") ?? ""}\n${await response.text()}`,
    };
  };
  return { gate, issuer, bound, bearer, call };
}

describe("AToolThatNeedsDPoP", () => {
  it("answers 429 to a user with too many unexpired proofs", async () => {
    const { bound, call } = await dpopGate({ maxProofsPerUser: 1 }, { anonymousListing: false });
    await call("DPoP", bound, "plain");
    const answer = await call("DPoP", bound, "plain");
    expect(answer.status).toBe(429);
    expect(answer.headers.get("retry-after")).toBe("5");
    expect(answer.headers.get("www-authenticate")).toBeNull();
  });

  it.each<[string, string, "bound" | "bearer" | "", string, number, string, string]>([
    ["a proven call", "DPoP", "bound", "proof", 200, "caller=user-1", ""],
    ["a plain tool", "DPoP", "bound", "plain", 200, "caller=user-1", ""],
    ["bearer on a plain tool", "Bearer", "bearer", "plain", 200, "caller=bob", ""],
    ["a public tool", "", "", "open", 200, "caller=anonymous", ""],
    ["a bearer token", "Bearer", "bearer", "proof", 401, 'DPoP error="invalid_token"', "Bearer "],
    ["no token", "", "", "proof", 401, 'DPoP scope="pay", resource_metadata=', "Bearer "],
    ["a stolen token", "Bearer", "bound", "open", 401, 'Bearer error="invalid_token"', "caller="],
    [
      "a missing scope",
      "DPoP",
      "bound",
      "pay",
      403,
      'DPoP error="insufficient_scope", scope="pay"',
      "Bearer ",
    ],
    ["no token, plain tool", "", "", "plain", 401, 'Bearer scope="pay", resource_metadata=', ""],
  ])("answers %s", async (_name, scheme, token, tool, status, says, not) => {
    const app = await dpopGate({ allowBearer: true });
    const result = await app.call(scheme, token ? app[token] : "", tool);
    expect(result.status).toBe(status);
    expect(result.says).toContain(says);
    if (not) {
      expect(result.says).not.toContain(not);
    }
  });

  it("checks the proof against the address of the server, wherever it is mounted", async () => {
    const app = await dpopGate({ allowBearer: true });
    const result = await app.call("DPoP", app.bound, "proof", "https://mcp.example.com/other");
    expect(result.status).toBe(200);
  });

  it("lets a browser read the nonce", async () => {
    const nonce = new ZitadelSealer([ZitadelSecret.from(testSecret)]);
    const app = await dpopGate({ allowBearer: true, nonce });
    const result = await app.call("DPoP", app.bound, "proof");
    expect(result.status).toBe(401);
    expect(result.says).toContain('DPoP error="use_dpop_nonce"');
    expect(result.headers.get("dpop-nonce")).not.toBeNull();
    const response = await app.gate.fetch(
      new Request(url, { method: "DELETE", headers: { origin: "https://mcp.example.com" } }),
    );
    expect(response.headers.get("access-control-expose-headers")).toContain("DPoP-Nonce");
  });

  it("sends a new nonce with a served call and with a refusal", async () => {
    const nonce = new ZitadelSealer([ZitadelSecret.from(testSecret)]);
    const app = await dpopGate({ allowBearer: true, nonce });
    const first = await app.call("DPoP", app.bound, "proof");
    const sealed = first.headers.get("dpop-nonce") as string;
    app.issuer.clock.advance(200);
    const served = await app.call("DPoP", app.bound, "proof", url, sealed);
    expect(served.status).toBe(200);
    expect(served.headers.get("dpop-nonce")).not.toBeNull();
    const refused = await app.call("DPoP", app.bound, "pay", url, sealed);
    expect(refused.status).toBe(403);
    expect(refused.headers.get("dpop-nonce")).not.toBeNull();
  });

  it("takes an empty Authorization header as none", async () => {
    const app = await dpopGate({ allowBearer: true });
    const response = await app.gate.fetch(
      new Request(url, {
        method: "POST",
        headers: {
          authorization: "",
          "content-type": "application/json",
          accept: "application/json, text/event-stream",
        },
        body: JSON.stringify({
          jsonrpc: "2.0",
          id: 1,
          method: "tools/call",
          params: { name: "open" },
        }),
      }),
    );
    expect(response.status).toBe(200);
  });

  it("leaves a signed body to a checker of signatures", async () => {
    const signer = await fakeSigner();
    const issuer = await ZitadelFakeIssuer.create();
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
    const gate = new ZitadelMcpEndpoint(auth, createMcpHandler(server), {
      resourceUrl: ZitadelResourceUrl.from(url),
      audiences: [ZitadelAudience.from(issuer.clientId)],
      proofs: [new ZitadelHttpSignatureChecker([signer.publicKey()], { clock: issuer.clock })],
    });
    const signed = await new ZitadelHttpSignatureSender(signer, { clock: issuer.clock }).prove(
      new Request(url, {
        method: "POST",
        headers: {
          "content-type": "application/json",
          accept: "application/json, text/event-stream",
        },
        body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/list" }),
      }),
      ZitadelAccessToken.from(await issuer.token()),
      undefined,
    );
    expect((await gate.fetch(signed)).status).toBe(200);
  });
});

describe("AGateWithoutBearerTokens", () => {
  it("refuses to build with anonymous listing", async () => {
    await expect(dpopGate({})).rejects.toThrow("config_invalid (anonymousListing)");
  });

  it.each<[string, string, "bound" | "bearer" | "", string, number, string]>([
    ["a proven call", "DPoP", "bound", "plain", 200, "caller=user-1"],
    ["a public rule", "DPoP", "bound", "open", 500, ""],
    ["a bearer token", "Bearer", "bearer", "plain", 401, 'DPoP error="invalid_token"'],
    ["no token", "", "", "open", 401, 'DPoP scope="pay", resource_metadata='],
  ])("answers %s", async (_name, scheme, token, tool, status, says) => {
    const app = await dpopGate({}, { anonymousListing: false });
    const result = await app.call(scheme, token ? app[token] : "", tool);
    expect(result.status).toBe(status);
    expect(result.says).toContain(says);
    expect(result.says).not.toContain("Bearer ");
  });

  it("says in its document that tokens must be bound", async () => {
    const app = await dpopGate({}, { anonymousListing: false });
    const document = await (await app.gate.metadata()).json();
    expect(document).toMatchObject({ dpop_bound_access_tokens_required: true });
  });
});

describe("ADPoPRuleNeedsAChecker", () => {
  it("answers 500 for a rule that no checker can serve", async () => {
    const app = await dpopGate(false);
    expect((await app.call("Bearer", app.bearer, "proof")).status).toBe(500);
  });
});

/**
 * A custom decider that answers each kind it names with one outcome, or fails.
 */
class Decides implements ZitadelDecider {
  readonly answers: readonly ZitadelSubject["kind"][];
  readonly #outcome: boolean | Error;

  constructor(answers: readonly ZitadelSubject["kind"][], outcome: boolean | Error) {
    this.answers = answers;
    this.#outcome = outcome;
  }

  async decide(questions: readonly ZitadelQuestion[]): Promise<readonly ZitadelAnswer[]> {
    if (this.#outcome instanceof Error) {
      throw this.#outcome;
    }
    return questions.map(() => ({ allowed: this.#outcome === true }));
  }
}

class FailsOnce implements ZitadelDecider {
  readonly answers: readonly ZitadelSubject["kind"][] = ["scope"];
  #calls = 0;

  async decide(questions: readonly ZitadelQuestion[]): Promise<readonly ZitadelAnswer[]> {
    this.#calls += 1;
    if (this.#calls === 1) {
      throw new ZitadelAuthError("server_unavailable", {});
    }
    return questions.map(() => ({ allowed: true }));
  }
}

const holder = { ...roles, "urn:zitadel:iam:user:resourceowner:id": "t" };
const scoped = { scope: "todos:delete" };

describe("ACustomDeciderAnswersRolesAndScopesOfTheGate", () => {
  it.each([
    ["refuses", false, 403],
    ["allows", true, 200],
  ])("%s a tool with a role when the custom decider says so", async (_name, outcome, status) => {
    const { call } = await setup({}, new Decides(["role"], outcome));
    expect((await call("admin", holder)).status).toBe(status);
  });

  it.each([
    ["refuses", false, 403],
    ["allows", true, 200],
  ])(
    "%s a resource with a role when the custom decider says so",
    async (_name, outcome, status) => {
      const { send, message } = await setup({}, new Decides(["role"], outcome));
      const response = await send(message("resources/read", { uri: "todo://archive" }), holder);
      expect(response.status).toBe(status);
    },
  );

  it.each([
    ["refuses", false, 403],
    ["allows", true, 200],
  ])("%s a prompt with a role when the custom decider says so", async (_name, outcome, status) => {
    const { hard } = bypass;
    const { request } = await hard({}, undefined, new Decides(["role"], outcome));
    expect((await request("prompts/get", { name: "ask" }, holder)).status).toBe(status);
  });

  it.each([
    ["refuses", false, 403],
    ["allows", true, 200],
  ])("%s a tool with a scope when the custom decider says so", async (_name, outcome, status) => {
    const { call } = await setup({}, new Decides(["scope"], outcome));
    expect((await call("scoped", scoped)).status).toBe(status);
  });

  it("names the insufficient scope when the custom decider refuses a scope", async () => {
    const { call } = await setup({}, new Decides(["scope"], false));
    const response = await call("scoped", scoped);
    expect(response.headers.get("www-authenticate")).toContain('error="insufficient_scope"');
  });

  it("hides a tool with a role that the custom decider refuses from the list", async () => {
    const { send, message } = await setup({}, new Decides(["role"], false));
    const body = await (await send(message("tools/list"), holder)).text();
    expect(body).toContain('"name":"plain"');
    expect(body).not.toContain('"name":"admin"');
  });

  it("lists a tool with a role that the custom decider allows", async () => {
    const { send, message } = await setup({}, new Decides(["role"], true));
    const body = await (await send(message("tools/list"), holder)).text();
    expect(body).toContain('"name":"admin"');
  });

  it("hides a tool with a scope that the custom decider refuses, when the token holds it", async () => {
    const { send, message } = await setup({}, new Decides(["scope"], false));
    const body = await (await send(message("tools/list"), scoped)).text();
    expect(body).not.toContain('"name":"scoped"');
  });

  it("hides a tool with a scope that the token lacks when the custom decider refuses it", async () => {
    const { send, message } = await setup({}, new Decides(["scope"], false));
    const body = await (await send(message("tools/list"), {})).text();
    expect(body).not.toContain('"name":"scoped"');
  });

  it("lists a tool with a scope that the token lacks when the custom decider allows it", async () => {
    const { send, message } = await setup({}, new Decides(["scope"], true));
    const body = await (await send(message("tools/list"), {})).text();
    expect(body).toContain('"name":"scoped"');
  });

  it("keeps the built-in scope check when the custom decider answers only roles", async () => {
    const { call } = await setup({}, new Decides(["role"], false));
    expect((await call("scoped", {})).status).toBe(403);
    expect((await call("scoped", scoped)).status).toBe(200);
  });

  it("keeps the built-in role check when the custom decider answers only scopes", async () => {
    const { call } = await setup({}, new Decides(["scope"], false));
    expect((await call("admin", {})).status).toBe(403);
    expect((await call("admin", holder)).status).toBe(200);
  });

  it("answers a temporary failure of the custom decider with 503 and a retry", async () => {
    const failure = new ZitadelAuthError("server_unavailable", {});
    const { call } = await setup({}, new Decides(["role"], failure));
    const response = await call("admin", holder);
    expect(response.status).toBe(503);
    expect(response.headers.get("retry-after")).toBe("5");
  });

  it("denies when the custom decider fails in a way that is not temporary", async () => {
    const { call } = await setup({}, new Decides(["role"], new Error("boom")));
    expect((await call("admin", holder)).status).toBe(403);
  });

  it("keeps a token without a team without roles, even when the custom decider allows", async () => {
    const { call } = await setup({}, new Decides(["role"], true));
    expect((await call("admin", roles)).status).toBe(403);
  });
});
