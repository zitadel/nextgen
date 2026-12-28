import {
  createMcpHandler,
  McpServer,
  ResourceTemplate,
  WebStandardStreamableHTTPServerTransport,
} from "@modelcontextprotocol/server";
import { z } from "zod";
import { ZitadelAuth } from "../../src/auth.ts";
import type { ZitadelCoazEvaluator } from "../../src/authzen/authzen.ts";
import { ZitadelAudience, ZitadelResourceUrl } from "../../src/identifier/identifier.ts";
import { create } from "../../src/policy/policy.ts";
import { ZitadelMcpEndpoint, type ZitadelMcpEndpointOptions } from "../../src/policy/endpoint.ts";
import { ZitadelFakeIssuer } from "../../src/testkit/index.ts";

const url = "https://mcp.example.com/mcp";
const roles = { "urn:zitadel:iam:org:project:roles": { admin: { t: "x" } } };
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
    policy: {
      entries: {
        open: {
          rule: {
            public: true,
          },
        },
        plain: {},
        mapped: {
          mapped: true,
        },
        public_mapped: {
          rule: {
            public: true,
          },
          mapped: true,
        },
        mapped_shown: {
          rule: {
            visibleToEveryone: true,
          },
          mapped: true,
        },
        admin: {
          rule: {
            roles: ["admin"],
          },
        },
        admin_shown: {
          rule: {
            roles: ["admin"],
            visibleToEveryone: true,
          },
        },
        plain_hidden: {
          rule: {
            visibleToEveryone: false,
          },
        },
      },
      anonymousLists: [
        {
          visibleToEveryone: false,
          names: ["admin_shown", "mapped_shown", "open", "plain"],
        },
        {
          visibleToEveryone: true,
          names: [
            "admin",
            "admin_shown",
            "mapped",
            "mapped_shown",
            "open",
            "plain",
            "public_mapped",
          ],
        },
      ],
      anonymousCalls: [
        {
          name: "plain",
          status: 401,
        },
        {
          name: "mapped",
          status: 401,
        },
        {
          name: "public_mapped",
          status: 401,
        },
        {
          name: "mapped_shown",
          status: 401,
        },
        {
          name: "open",
          status: 200,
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
  } as {
    callers: Record<string, { team: string; roles: string[]; scopes: string[] }>;
    visibility: {
      entries: Record<string, Record<string, unknown> | null>;
      lists: { visibleToEveryone: boolean; caller: string | null; names: string[] }[];
      calls: { caller: string | null; tool: string; status: number }[];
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
    policy: {
      entries: Record<string, { rule?: Record<string, unknown>; mapped?: boolean }>;
      anonymousLists: { visibleToEveryone: boolean; names: string[] }[];
      anonymousCalls: { name: string; status: number }[];
    };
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
    const auth = new ZitadelAuth(issuer.config(), { fetch: issuer.fetch, clock: issuer.clock });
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
    return { built, request };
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

describe("SharedVisibilityVectors", () => {
  it.each(sharedVectors.shared.visibility.lists)(
    "lists with the gate $visibleToEveryone to $caller",
    async ({ visibleToEveryone, caller, names: expected }) => {
      const { gate, entries } = sharedVectors;
      const { request } = await gate(entries, { visibleToEveryone });
      const raw = await (await request(caller, "tools/list")).text();
      const data = raw.split("\n").find((line) => line.startsWith("data:"));
      const { result } = JSON.parse(data?.slice(5) ?? raw) as {
        result: { tools: { name: string }[] };
      };
      expect(result.tools.map((one) => one.name).sort()).toEqual(expected);
    },
  );

  it.each(sharedVectors.shared.visibility.calls)(
    "answers a call of $tool by $caller with $status",
    async ({ caller, tool, status }) => {
      const { gate, entries } = sharedVectors;
      const { request } = await gate(entries, { visibleToEveryone: true });
      expect((await request(caller, "tools/call", { name: tool })).status).toBe(status);
    },
  );
});

describe("SharedMalformedVisibilityIsRefused", () => {
  it.each(sharedVectors.shared.visibility.malformed)(
    "answers the broken rule %j with 500",
    async (value) => {
      const { done, meta, gate } = sharedVectors;
      const { request } = await gate(() => {
        const made = new McpServer({ name: "shared", version: "1" });
        made.registerTool("broken", meta(value), done);
        return made;
      });
      expect((await request("ada", "tools/call", { name: "broken" })).status).toBe(500);
    },
  );
});

describe("ListsShowWhatTheCallerCanCall", () => {
  it("leaves an entry with a broken rule out of its list", async () => {
    const { text, made, hard, names } = bypass;
    const { request } = await hard(
      {},
      createMcpHandler(() => {
        const server = made();
        server.registerTool("broken", { _meta: { "com.zitadel/access": null } }, async () =>
          text("broken"),
        );
        return server;
      }),
    );
    const listed = await names(await request("tools/list", {}, {}), "name");
    expect(listed).toEqual(["plain", "pub", "scoped"]);
  });

  it.each([
    ["every tool by the gate", { visibleToEveryone: true }, undefined],
    ["every tool by the gate, also to a user", { visibleToEveryone: true }, {}],
  ] as const)("lists %s", async (_name, options, claims) => {
    const { hard, names } = bypass;
    const { request } = await hard(options);
    await expect(names(await request("tools/list", {}, claims), "name")).resolves.toEqual([
      "admin",
      "machine",
      "owner_team",
      "plain",
      "pub",
      "scoped",
    ]);
    expect((await request("tools/call", { name: "admin" }, claims)).status).toBe(
      claims === undefined ? 401 : 403,
    );
  });

  it("lists nothing without a token when anonymous listing is off", async () => {
    const { hard } = bypass;
    const { request } = await hard({ anonymousListing: false, visibleToEveryone: true });
    expect((await request("tools/list")).status).toBe(401);
  });

  it.each([
    ["tools/list", "name", "shown"],
    ["prompts/list", "name", "shown"],
    ["resources/list", "uri", "note://shown"],
    ["resources/templates/list", "uriTemplate", "shown://{id}"],
  ] as const)("lets one entry of %s be visible to everyone", async (method, key, shown) => {
    const { hard, names, visible } = bypass;
    const { request } = await hard({}, createMcpHandler(visible));
    await expect(names(await request(method), key)).resolves.toEqual([shown]);
    await expect(names(await request(method, {}, {}), key)).resolves.toEqual([shown]);
  });

  it.each([
    ["tools/list", "name", ["hidden"]],
    ["prompts/list", "name", ["hidden"]],
    ["resources/list", "uri", ["note://hidden"]],
    ["resources/templates/list", "uriTemplate", ["hidden://{id}"]],
  ] as const)("lets one entry of %s stay hidden from the rest", async (method, key, hidden) => {
    const { hard, names, visible } = bypass;
    const { request } = await hard({ visibleToEveryone: true }, createMcpHandler(visible));
    const listed = await names(await request(method), key);
    expect(listed).toHaveLength(2);
    expect(listed).not.toContain(hidden[0]);
  });

  it.each([
    [false, true, true, ["note://one"]],
    [false, true, false, []],
    [false, true, undefined, []],
    [false, undefined, true, []],
    [false, undefined, undefined, []],
    [true, undefined, false, []],
    [true, false, undefined, []],
    [true, undefined, undefined, ["note://one"]],
  ] as const)(
    "lists a resource with the gate %s, its rule %s and its template %s",
    async (gate, own, template, expected) => {
      const { hard, names, overlap } = bypass;
      const { request } = await hard(
        { visibleToEveryone: gate },
        createMcpHandler(overlap(own, template)),
      );
      await expect(names(await request("resources/list", {}, {}), "uri")).resolves.toEqual(
        expected,
      );
    },
  );

  it("hides an entry with a mapping that no decision point can check", async () => {
    const { hard, names } = bypass;
    const { request } = await hard({ visibleToEveryone: true });
    const listed = await names(await request("tools/list"), "name");
    expect(listed).not.toContain("mapped");
    expect(listed).not.toContain("pubmapped");
  });

  it.each([
    ["tools/call", { name: "shown" }],
    ["prompts/get", { name: "shown" }],
    ["resources/read", { uri: "note://shown" }],
  ] as const)("never lets %s run because the entry is visible", async (method, params) => {
    const { hard, visible } = bypass;
    const { request } = await hard({ visibleToEveryone: true }, createMcpHandler(visible));
    expect((await request(method, params)).status).toBe(401);
    expect((await request(method, params, {})).status).toBe(403);
  });

  it.each([
    ["nobody", undefined, ["plain", "pub"]],
    ["a user without roles", {}, ["plain", "pub", "scoped"]],
    ["an admin", { ...bypass.team, ...roles }, ["admin", "owner_team", "plain", "pub", "scoped"]],
  ] as const)("lists to %s only the tools that it can call", async (_name, claims, tools) => {
    const { hard, names } = bypass;
    const { request } = await hard();
    await expect(names(await request("tools/list", {}, claims), "name")).resolves.toEqual(tools);
  });

  it.each([
    ["prompts/list", "name", [], ["ask"]],
    ["resources/list", "uri", [], ["note://hidden"]],
    [
      "resources/templates/list",
      "uriTemplate",
      ["https://files.example/{+path}"],
      ["https://files.example/{+path}", "note://{+rest}", "note://{id}"],
    ],
  ] as const)("filters %s", async (method, key, plain, admin) => {
    const { team, hard, names } = bypass;
    const { request } = await hard();
    const found = async (claims: Record<string, unknown>) =>
      names(await request(method, {}, claims), key);
    await expect(found({})).resolves.toEqual(
      method === "resources/templates/list" ? [...plain, "note://{+rest}"].sort() : plain,
    );
    await expect(found({ ...team, ...roles })).resolves.toEqual(admin);
  });

  it("filters a list that a stateful transport replays", async () => {
    const { listing, session, stateful, first } = outgoing;
    const { send, events } = await stateful();
    const listed = await (await send(listing, session)).text();
    expect(listed).toContain('"plain"');
    expect(listed).not.toContain('"secret"');
    const priming = events.filter((event) => Object.keys(event.message).length === 0).at(-1);
    const replay = await send(undefined, { ...session, "last-event-id": priming?.id as string });
    const text = await first(replay);
    expect(text).toContain('"plain"');
    expect(text).not.toContain('"secret"');
  });

  it("passes a notification on a stream that stays open", async () => {
    const { session, stateful, first } = outgoing;
    const { send, made } = await stateful();
    const stream = await send(undefined, session);
    made.sendToolListChanged();
    await expect(first(stream)).resolves.toContain("list_changed");
  });

  it.each([{}, { "x-json": "1" }] as Record<string, string>[])(
    "filters a list that answers another method %j",
    async (headers) => {
      const { gated, misrouted } = outgoing;
      const { send } = await gated(misrouted);
      const ping = { jsonrpc: "2.0", id: 1, method: "ping" };
      const text = await (await send(ping, headers)).text();
      expect(text).not.toContain("secret");
    },
  );

  it.each([
    ["text that is no JSON", () => outgoing.json("secret")],
    [
      "a result without the list",
      () => outgoing.json('{"jsonrpc":"2.0","id":77,"result":{"x":"secret"}}'),
    ],
    [
      "a list that is no array",
      () => outgoing.json('{"jsonrpc":"2.0","id":77,"result":{"tools":"secret"}}'),
    ],
    ["another content type", () => outgoing.json("secret", "text/plain")],
  ] as const)("never passes %s as a list", async (_name, answer) => {
    const { listing, gated, listAnswer } = outgoing;
    const { send } = await gated(listAnswer(answer));
    const text = await (await send({ ...listing, id: 77 })).text();
    expect(text).not.toContain("secret");
    expect(text).toContain("-32603");
  });
});

describe("ThePolicyFiltersLists", () => {
  it("lists only what the decision point allows, and asks nothing about arguments", async () => {
    const { hard, names } = bypass;
    const evaluate = vi.fn<ZitadelCoazEvaluator["evaluate"]>(async (questions) =>
      questions.map((one) => ({ allowed: one.resource.id !== "plain" })),
    );
    const { request } = await hard({ decider: { evaluate } });
    await expect(names(await request("tools/list", {}, {}), "name")).resolves.toEqual([
      "mapped",
      "pub",
      "pubmapped",
      "scoped",
    ]);
  });
});

describe("AListWithoutAPolicyAnswerFails", () => {
  it("answers a list with an error when the decision point is down", async () => {
    const { hard } = bypass;
    let calls = 0;
    const evaluate: ZitadelCoazEvaluator["evaluate"] = async (questions) => {
      if (calls++ > 0) {
        throw new Error("down");
      }
      return questions.map(() => ({ allowed: true }));
    };
    const { request } = await hard({ decider: { evaluate } });
    const response = await request("tools/list", {}, {});
    await expect(response.text()).resolves.toContain('"error":{"code":-32603');
  });
});

describe("AFilteredListIsOnePageWithoutACursor", () => {
  it("returns every page of a list as one, without a cursor", async () => {
    const { listing, gated } = outgoing;
    const paged: ConstructorParameters<typeof ZitadelMcpEndpoint>[1] = {
      fetch: async (request) => {
        const message = (await request.json()) as {
          id: unknown;
          method: string;
          params?: { cursor?: string };
        };
        const at = message.params?.cursor;
        const result =
          message.method !== "tools/list"
            ? {}
            : at === undefined
              ? { tools: [{ name: "a" }], nextCursor: "hidden-name" }
              : { tools: [{ name: "b" }] };
        const field = {
          "prompts/list": "prompts",
          "resources/list": "resources",
          "resources/templates/list": "resourceTemplates",
        }[message.method];
        return Response.json({
          jsonrpc: "2.0",
          id: message.id,
          result: field === undefined ? result : { [field]: [] },
        });
      },
    };
    const { send } = await gated(paged);
    const text = await (await send(listing)).text();
    expect(text).not.toContain("hidden-name");
    expect(JSON.parse(text).result.tools.map((tool: { name: string }) => tool.name)).toEqual([
      "a",
      "b",
    ]);
  });

  it("does not pass the cursor of a client to the server", async () => {
    const { listing, gated, pages } = outgoing;
    const seen: (string | undefined)[] = [];
    const { send } = await gated(pages(2, seen));
    await send({ ...listing, params: { cursor: "1" } });
    expect(seen).toEqual([undefined]);
  });
});

describe("TheFirstRequestsAreFilteredToo", () => {
  it("filters lists that are asked for at once on a fresh stateful gate", async () => {
    const { listing, session, stateful } = outgoing;
    const { send } = await stateful();
    const answers = await Promise.all(
      [5, 6].map(async (id) => (await send({ ...listing, id }, session)).text()),
    );
    for (const text of answers) {
      expect(text).toContain('"plain"');
      expect(text).not.toContain('"secret"');
    }
  });
});

describe("AtMost100PagesAreRead", () => {
  it("has no rules when the server has more pages than the gate reads", async () => {
    const { gated, pages } = outgoing;
    // has no rules when the server has more pages than the gate reads
    {
      const { send } = await gated(pages(101));
      const call = { jsonrpc: "2.0", id: 3, method: "tools/call", params: { name: "t0" } };
      expect((await send(call)).status).toBe(503);
    }
    // reads exactly as many pages as the limit allows
    {
      const { send } = await gated(pages(100));
      const call = { jsonrpc: "2.0", id: 3, method: "tools/call", params: { name: "t0" } };
      expect((await send(call)).status).toBe(200);
    }
  });

  it("reads all pages of a list that answers another method", async () => {
    const { gated, pages, names } = outgoing;
    const { send } = await gated(pages(2));
    await expect(names(await send({ jsonrpc: "2.0", id: 1, method: "ping" }))).resolves.toEqual([
      "t0",
      "t1",
    ]);
  });
});

describe("SharedPolicyVisibilityVectors", () => {
  const { shared, done, gate } = sharedVectors;

  const made = () => {
    const server = new McpServer({ name: "shared", version: "1" });
    for (const [name, { rule: value, mapped }] of Object.entries(shared.policy.entries)) {
      const meta = {
        ...(value && { "com.zitadel/access": value }),
        ...(mapped &&
          create({ coaz: [{ action: { name: "use" }, resource: { type: "entry", id: name } }] })),
      };
      server.registerTool(name, { _meta: meta }, done);
    }
    return server;
  };

  it.each(shared.policy.anonymousLists)(
    "lists with the gate $visibleToEveryone to a caller without a token",
    async ({ visibleToEveryone, names: expected }) => {
      const evaluate = vi.fn<ZitadelCoazEvaluator["evaluate"]>(async (questions) =>
        questions.map(() => ({ allowed: true })),
      );
      const { request } = await gate(made, { decider: { evaluate }, visibleToEveryone });
      const listed = await (await request(null, "tools/list")).text();
      // A mapping in the list names its action too, which is not an entry.
      const found = [...listed.matchAll(/"name":"([a-z_]+)"/g)]
        .map((match) => match[1])
        .filter((name) => name !== "use");
      expect(found.sort(), String(visibleToEveryone)).toEqual([...expected].sort());
      for (const one of shared.policy.anonymousCalls) {
        const { name, status } = one;
        expect([name, (await request(null, "tools/call", { name })).status]).toEqual([
          name,
          status,
        ]);
      }
      expect(evaluate).not.toHaveBeenCalled();
    },
  );
});

describe("ADenialDoesNotHideTheEntriesAfterIt", () => {
  it("lists the entries after a denied one", async () => {
    // A decision point that stops at its first no must not hide what comes after.
    const denied = new Set(["b", "d"]);
    const evaluate: ZitadelCoazEvaluator["evaluate"] = async (questions) => {
      const stop = questions.findIndex((one) => denied.has(one.resource.id));
      return questions.map((_one, at) => ({ allowed: stop === -1 || at < stop }));
    };
    const { gate, done } = sharedVectors;
    const { request } = await gate(
      () => {
        const server = new McpServer({ name: "x", version: "1" });
        for (const name of ["a", "b", "c", "d", "e"]) {
          server.registerTool(name, {}, done);
        }
        return server;
      },
      { decider: { evaluate } },
    );
    const listed = await (await request("ada", "tools/list")).text();
    expect([...listed.matchAll(/"name":"([a-e])"/g)].map((match) => match[1])).toEqual([
      "a",
      "c",
      "e",
    ]);
  });
});
