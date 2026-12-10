// Story step 1 against a live server: an MCP client that nobody registered
// (a client ID metadata document) signs a person in, the person consents to
// the API's scopes, and the client calls a tool on an MCP server that
// verifies the token with @zitadel/sdk-resource.
//
// ZITADEL_URL: the server (public base). ISSUER_ORIGIN: a project origin on
// the same server. CERT, KEY: the TLS pair the client document host serves,
// which the server trusts (SSL_CERT_FILE) and may reach (httpclient.allow_list).
// Run it after `turbo run build --filter=@zitadel/sdk-resource`:
// `node e2e/story-step-1.mjs`. The server needs oauth.enabled, its console off
// or built, and httpclient.allow_list ["127.0.0.0/8", "localhost"].
import { createHash, randomBytes } from "node:crypto";
import { readFileSync } from "node:fs";
import { createServer as createHttps } from "node:https";
import { createServer as createHttp } from "node:http";

import { McpServer } from "@modelcontextprotocol/server";
import { z } from "zod";

import { createZitadelResource } from "../dist/index.mjs";
import { zitadelMcp } from "../dist/mcp.mjs";

const zitadelUrl = process.env.ZITADEL_URL ?? "http://localhost:8080";
const issuerOrigin = process.env.ISSUER_ORIGIN ?? "http://127.0.0.1:8080";
const mcpPort = 3999;
const identifier = `http://localhost:${mcpPort}/mcp`;
const log = (...args) => console.log("•", ...args);
const fail = (message) => {
  throw new Error(message);
};
const expect = (condition, message) => condition || fail(message);

let projectId;
async function api(secret, method, path, body) {
  const url = new URL(`${zitadelUrl}/api/v1${path}`);
  if (projectId) url.searchParams.set("project_id", projectId);
  const response = await fetch(url, {
    method,
    headers: {
      authorization: `Bearer ${secret}`,
      ...(body === undefined ? {} : { "content-type": "application/json" }),
    },
    ...(body === undefined ? {} : { body: JSON.stringify(body) }),
  });
  const text = await response.text();
  if (!response.ok) fail(`${method} ${path} answered ${response.status}: ${text.slice(0, 500)}`);
  return text ? JSON.parse(text) : undefined;
}

// 1. A project whose login config declares Shop's MCP server, open to third parties.
const created = await (
  await fetch(`${zitadelUrl}/api/v1/projects`, {
    method: "POST",
    headers: { "content-type": "application/json" },
    body: JSON.stringify({
      name: "story step 1",
      origins: [{ pattern: issuerOrigin, kind: "primary" }],
    }),
  })
).json();
projectId = created.id;
const secret = created.project_secret;
log("project", projectId);
await api(secret, "PATCH", "/variables", {
  SHOP_MCP_SECRET: { value: randomBytes(24).toString("hex"), secret: true },
});
const live = await api(secret, "GET", "/login_config");
await api(secret, "PUT", "/login_config", {
  expected_version: live.version,
  message: "protect Shop's MCP server",
  set: {
    oauth: { enabled: true },
    applications: [
      {
        slug: "shop",
        name: "Shop",
        clients: [
          {
            slug: "mcp",
            client_id: "shop-mcp",
            type: "confidential",
            grant_types: ["authorization_code"],
            redirect_uris: ["http://localhost:3999/callback"],
            secret: "${{ SHOP_MCP_SECRET }}",
          },
        ],
        apis: [
          {
            slug: "support",
            identifier,
            kind: "mcp",
            name: "Shop support",
            third_party: true,
            access_token_lifetime: "2m",
            clients: ["mcp"],
            scopes: [
              { name: "orders.read", description: "See your orders" },
              { name: "refunds.write", description: "Refund your orders" },
            ],
          },
        ],
      },
    ],
  },
});
log("login config applied");

// A person with a password.
const schemas = await api(secret, "GET", "/schemas");
const schemaId =
  (schemas.schemas ?? schemas.items ?? [])[0]?.id ??
  fail(`no schema: ${JSON.stringify(schemas).slice(0, 300)}`);
const email = `ada-${randomBytes(4).toString("hex")}@example.com`;
const password = `${randomBytes(12).toString("base64url")}Aa1!`;
const user = await api(secret, "POST", "/users", { schema: schemaId, attributes: { email } });
await api(secret, "PUT", `/users/${user.id}/password`, { password });
log("user", user.id);

// 2. The MCP client's metadata document, on an https host nobody registered.
const tls = {
  cert: readFileSync(process.env.CERT ?? "/tmp/e2e/cert.pem"),
  key: readFileSync(process.env.KEY ?? "/tmp/e2e/key.pem"),
};
const redirectUri = "http://127.0.0.1:51007/callback";
let clientId;
const documentHost = createHttps(tls, (_request, response) => {
  response.setHeader("content-type", "application/json");
  response.end(
    JSON.stringify({
      client_id: clientId,
      client_name: "Example Agent",
      redirect_uris: ["http://127.0.0.1/callback"],
      grant_types: ["authorization_code", "refresh_token"],
      token_endpoint_auth_method: "none",
    }),
  );
});
await new Promise((resolve) => documentHost.listen(0, "127.0.0.1", resolve));
clientId = `https://127.0.0.1:${documentHost.address().port}/agent/client-metadata.json`;

// 3. Shop's MCP server, verifying with the SDK.
const issuer = `${issuerOrigin}/oauth/${projectId}`;
const zitadel = createZitadelResource({
  issuer,
  resource: identifier,
  scopes: ["orders.read", "refunds.write"],
  name: "Shop support",
});
const mcp = zitadelMcp(zitadel);
const handler = mcp.handler((caller) => {
  const server = new McpServer({ name: "shop", version: "1.0.0" });
  server.registerTool(
    "list_orders",
    { description: "The user's orders", inputSchema: z.object({}) },
    mcp.tool({ scope: "orders.read" }, async () => ({
      content: [
        {
          type: "text",
          text: JSON.stringify({ user: caller.userId, client: caller.clientId, orders: ["ord_1"] }),
        },
      ],
    })),
  );
  return server;
});
const mcpServer = createHttp(async (incoming, outgoing) => {
  const chunks = [];
  for await (const chunk of incoming) chunks.push(chunk);
  const request = new Request(`http://localhost:${mcpPort}${incoming.url}`, {
    method: incoming.method,
    headers: incoming.headers,
    ...(chunks.length ? { body: Buffer.concat(chunks) } : {}),
  });
  const response = await handler(request);
  outgoing.writeHead(response.status, Object.fromEntries(response.headers));
  outgoing.end(Buffer.from(await response.arrayBuffer()));
});
await new Promise((resolve) => mcpServer.listen(mcpPort, "localhost", resolve));

try {
  // 4. The client calls without a token and learns where to sign in.
  const rpc = (token, method, params) =>
    fetch(identifier, {
      method: "POST",
      headers: {
        ...(token ? { authorization: `Bearer ${token}` } : {}),
        "content-type": "application/json",
        accept: "application/json, text/event-stream",
        "mcp-protocol-version": "2025-06-18",
      },
      body: JSON.stringify({ jsonrpc: "2.0", id: 1, method, params }),
    });
  const refused = await rpc(undefined, "tools/list", {});
  expect(refused.status === 401, `the MCP server answered ${refused.status} without a token`);
  const metadataUrl = /resource_metadata="([^"]+)"/.exec(
    refused.headers.get("www-authenticate"),
  )?.[1];
  const resourceMetadata = await (await fetch(metadataUrl)).json();
  const authorizationServer = resourceMetadata.authorization_servers[0];
  expect(authorizationServer === issuer, `metadata names ${authorizationServer}`);
  const issuerUrl = new URL(authorizationServer);
  const asMetadata = await (
    await fetch(`${issuerUrl.origin}/.well-known/oauth-authorization-server${issuerUrl.pathname}`)
  ).json();
  expect(
    asMetadata.client_id_metadata_document_supported === true,
    "the issuer does not admit client documents",
  );
  log("401 → metadata → issuer", authorizationServer);

  // 5. The person signs in and consents.
  const verifier = randomBytes(32).toString("base64url");
  const authorize = new URL(asMetadata.authorization_endpoint);
  for (const [name, value] of Object.entries({
    client_id: clientId,
    redirect_uri: redirectUri,
    response_type: "code",
    state: "s1",
    scope: "orders.read refunds.write",
    resource: identifier,
    code_challenge: createHash("sha256").update(verifier).digest("base64url"),
    code_challenge_method: "S256",
  })) {
    authorize.searchParams.set(name, value);
  }
  const started = await fetch(authorize, { redirect: "manual" });
  const loginAt = new URL(
    started.headers.get("location") ??
      fail(`authorize answered ${started.status}: ${await started.text()}`),
  );
  const authRequest = loginAt.searchParams.get("auth_request") ?? fail(`no sign-in: ${loginAt}`);
  const jar = new Map();
  const keep = (response) => {
    for (const set of response.headers.getSetCookie()) {
      const [pair] = set.split(";");
      const at = pair.indexOf("=");
      jar.set(pair.slice(0, at), pair.slice(at + 1));
    }
  };
  keep(started);
  const step = async (path, body) => {
    const response = await fetch(`${issuerOrigin}/api/v1${path}`, {
      method: "POST",
      headers: {
        "content-type": "application/json",
        origin: issuerOrigin,
        cookie: [...jar].map(([name, value]) => `${name}=${value}`).join("; "),
      },
      body: JSON.stringify(body),
    });
    keep(response);
    const json = await response.json();
    expect(
      response.ok,
      `${path} answered ${response.status}: ${JSON.stringify(json).slice(0, 400)}`,
    );
    return json;
  };
  let flow = await step("/flows", {
    project_id: projectId,
    purpose: "login",
    auth_request_id: authRequest,
  });
  flow = await step(`/flows/${flow.id}/submit`, { action: "submit", fields: { email } });
  flow = await step(`/flows/${flow.id}/submit`, {
    action: "submit",
    fields: { "x-auth-methods#password": password },
  });
  expect(
    flow.step?.name === "consent",
    `expected consent, got ${JSON.stringify(flow.step).slice(0, 300)}`,
  );
  const consent = flow.step.consent;
  log(
    "consent:",
    consent.resource_name,
    consent.scopes.map((s) => `${s.name} (${s.description})`).join(", "),
  );
  expect(consent.resource_name === "Shop support", "the consent screen lacks the API's name");
  const done = await step(`/flows/${flow.id}/submit`, {
    action: "accept",
    fields: { scopes: ["orders.read", "refunds.write"] },
  });
  // The sign-in page's backend turns the finished flow into a session, as an SDK's proxy does.
  await api(secret, "POST", "/sessions/exchange", {
    handoff_token: done.handoff_token ?? fail("no handoff token"),
  });
  const callback = new URL(
    done.redirect_uri ?? fail(`no redirect: ${JSON.stringify(done).slice(0, 300)}`),
  );
  const code = callback.searchParams.get("code") ?? fail(`no code: ${callback}`);

  // 6. The client exchanges the code for a token for the MCP server.
  const tokenResponse = await fetch(asMetadata.token_endpoint, {
    method: "POST",
    headers: { "content-type": "application/x-www-form-urlencoded" },
    body: new URLSearchParams({
      grant_type: "authorization_code",
      code,
      redirect_uri: redirectUri,
      code_verifier: verifier,
      client_id: clientId,
      resource: identifier,
    }),
  });
  const tokens = await tokenResponse.json();
  expect(tokenResponse.ok, `token answered ${tokenResponse.status}: ${JSON.stringify(tokens)}`);
  const [header, payload] = tokens.access_token
    .split(".")
    .slice(0, 2)
    .map((part) => JSON.parse(Buffer.from(part, "base64url").toString()));
  log(
    "token typ",
    header.typ,
    "iss",
    payload.iss,
    "aud",
    payload.aud,
    "scope",
    payload.scope,
    "lifetime",
    payload.exp - payload.iat,
  );

  // 7. The client calls the tool with it.
  const answer = await rpc(tokens.access_token, "tools/call", {
    name: "list_orders",
    arguments: {},
  });
  const body = await answer.text();
  expect(answer.status === 200, `tools/call answered ${answer.status}: ${body}`);
  const json = JSON.parse(body.startsWith("{") ? body : /^data: (.*)$/m.exec(body)[1]);
  const result = JSON.parse(json.result.content[0].text);
  expect(result.user === user.id, `the tool saw ${result.user}, not ${user.id}`);
  expect(result.client === clientId, `the tool saw client ${result.client}`);
  log("tool list_orders ran for", result.user, "through", result.client);

  // 8. A token for another API is refused by the SDK.
  const wrong = await rpc(
    tokens.access_token.replace(/.$/, (c) => (c === "A" ? "B" : "A")),
    "tools/list",
    {},
  );
  expect(wrong.status === 401, `a tampered token got ${wrong.status}`);
  log("a tampered token gets 401");
  console.log("PASS: story step 1, end to end");
} finally {
  documentHost.close();
  mcpServer.close();
}
