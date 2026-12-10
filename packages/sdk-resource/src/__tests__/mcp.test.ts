import { McpServer } from "@modelcontextprotocol/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";

import { createZitadelResource, ZitadelApprovalPending, ZitadelDenied } from "../index";
import { zitadelMcp } from "../mcp";
import { fakeProject, withToken } from "./testing";

afterEach(() => {
  vi.unstubAllGlobals();
});

/**

 * An MCP server with tools that need a scope, wait for an approval, or are denied.

 */
function shop() {
  const project = fakeProject();
  const zitadel = createZitadelResource({
    issuer: project.issuer,
    resource: project.resource,
    scopes: ["orders.read", "refunds.write"],
  });
  const mcp = zitadelMcp(zitadel);
  const handler = mcp.handler(() => {
    const server = new McpServer({ name: "shop", version: "1.0.0" });
    server.registerTool(
      "whoami",
      { inputSchema: z.object({}) },
      mcp.tool({ scope: "orders.read" }, async (_args, ctx) => ({
        content: [{ type: "text", text: mcp.caller(ctx).userId }],
      })),
    );
    server.registerTool(
      "refund",
      { inputSchema: z.object({ amount: z.number() }), _meta: mcp.approvalView },
      mcp.tool({ scope: "refunds.write" }, async ({ amount }) => {
        if (amount > 5000) {
          throw new ZitadelDenied("dec_2", undefined, "too_much");
        }
        throw new ZitadelApprovalPending("dec_1", "https://auth.shop.test/approvals/apr_1", {
          action: "refund.create",
          context: { amount, currency: "USD" },
          rule: "medium",
          required: 1,
          given: 0,
        });
      }),
    );
    return server;
  });
  return { project, handler, zitadel };
}

/**
 * The result of one JSON-RPC request to the handler, JSON or a one-event stream.
 */
async function rpc(
  handler: (request: Request) => Promise<Response>,
  url: string,
  token: string,
  method: string,
  params: Record<string, unknown> = {},
): Promise<Record<string, unknown>> {
  const response = await handler(
    withToken(url, token, {
      method: "POST",
      headers: {
        "content-type": "application/json",
        accept: "application/json, text/event-stream",
        "mcp-protocol-version": "2025-06-18",
      },
      body: JSON.stringify({ jsonrpc: "2.0", id: 1, method, params }),
    }),
  );
  const body = await response.text();
  const json = body.startsWith("{") ? body : (/^data: (.*)$/m.exec(body)?.[1] ?? "");
  const message = JSON.parse(json) as { result?: Record<string, unknown>; error?: unknown };
  expect(message.error, body).toBeUndefined();
  return message.result ?? {};
}

const call = (
  url: string,
  token: string | undefined,
  name: string,
  args: Record<string, unknown>,
) =>
  withToken(url, token, {
    method: "POST",
    headers: {
      "content-type": "application/json",
      accept: "application/json, text/event-stream",
      "mcp-protocol-version": "2025-06-18",
    },
    body: JSON.stringify({
      jsonrpc: "2.0",
      id: 1,
      method: "tools/call",
      params: { name, arguments: args },
    }),
  });

/**

 * The text of the tool result in an MCP answer, JSON or a one-event stream.

 */
async function toolResult(response: Response): Promise<{ text: string; isError?: boolean }> {
  const body = await response.text();
  const json = body.startsWith("{") ? body : (/^data: (.*)$/m.exec(body)?.[1] ?? "");
  const message = JSON.parse(json) as {
    result?: { content: Array<{ text: string }>; isError?: boolean };
    error?: unknown;
  };
  expect(message.error, body).toBeUndefined();
  return { text: message.result?.content[0]?.text ?? "", isError: message.result?.isError };
}

describe("zitadelMcp", () => {
  it("answers 401 with the metadata URL, and serves the metadata", async () => {
    const { project, handler } = shop();

    const refused = await handler(call(project.resource, undefined, "whoami", {}));
    expect(refused.status).toBe(401);
    const challenge = refused.headers.get("www-authenticate") ?? "";
    expect(challenge).toContain('resource_metadata="');
    expect(challenge).not.toContain("error=");

    const metadataUrl = /resource_metadata="([^"]+)"/.exec(challenge)?.[1] ?? "";
    const metadata = await handler(new Request(metadataUrl));
    expect(metadata.status).toBe(200);
    expect(await metadata.json()).toMatchObject({
      resource: project.resource,
      authorization_servers: [project.issuer],
    });
  });

  it("says invalid_token when the token does not verify", async () => {
    const { project, handler } = shop();

    const refused = await handler(
      call(project.resource, project.token({ aud: "https://x.test" }), "whoami", {}),
    );

    expect(refused.status).toBe(401);
    expect(refused.headers.get("www-authenticate")).toContain('error="invalid_token"');
  });

  it("runs a tool for the verified caller", async () => {
    const { project, handler } = shop();

    const answer = await handler(call(project.resource, project.token(), "whoami", {}));

    expect(answer.status).toBe(200);
    expect(await toolResult(answer)).toEqual({ text: "user_1" });
  });

  it("refuses a tool whose scope the token lacks", async () => {
    const { project, handler } = shop();

    const answer = await handler(
      call(project.resource, project.token({ scope: "orders.read" }), "refund", { amount: 10 }),
    );

    expect(await toolResult(answer)).toEqual({
      text: expect.stringContaining("lacks the scope refunds.write"),
      isError: true,
    });
  });

  it("tells the agent an approver must approve, not the person, with the URL and the decision to resume", async () => {
    const { project, handler } = shop();

    const answer = await toolResult(
      await handler(call(project.resource, project.token(), "refund", { amount: 600 })),
    );

    expect(answer.isError).toBeUndefined();
    expect(answer.text).toContain("https://auth.shop.test/approvals/apr_1");
    expect(answer.text).toContain('decision_id "dec_1"');
    expect(answer.text).toContain("the person it acts for cannot approve it");
    expect(answer.text).not.toMatch(/ask the user to approve/i);
  });

  it("hands the approval view what waits, as structured content", async () => {
    const { project, handler } = shop();

    const result = await rpc(handler, project.resource, project.token(), "tools/call", {
      name: "refund",
      arguments: { amount: 600 },
    });

    expect(result.structuredContent).toEqual({
      approval: {
        decision_id: "dec_1",
        url: "https://auth.shop.test/approvals/apr_1",
        status: "pending",
        action: "refund.create",
        context: { amount: 600, currency: "USD" },
        rule: "medium",
        required: 1,
        given: 0,
      },
    });
  });

  it("links a tool that waits to the approval view, and serves the view", async () => {
    const { project, handler } = shop();
    const token = project.token();

    const { tools } = (await rpc(handler, project.resource, token, "tools/list")) as {
      tools: Array<{ name: string; _meta?: { ui?: Record<string, unknown> } }>;
    };
    const named = (name: string) => tools.find((tool) => tool.name === name);
    expect(named("refund")?._meta?.ui).toEqual({ resourceUri: "ui://zitadel/approval" });
    expect(named("whoami")?._meta).toBeUndefined();
    expect(named("zitadel_approval_status")?._meta?.ui).toEqual({ visibility: ["app"] });

    const { contents } = (await rpc(handler, project.resource, token, "resources/read", {
      uri: "ui://zitadel/approval",
    })) as { contents: Array<{ mimeType: string; text: string; _meta?: { ui?: unknown } }> };
    expect(contents).toHaveLength(1);
    const page = contents[0];
    expect(page?.mimeType).toBe("text/html;profile=mcp-app");
    expect(page?._meta?.ui).toEqual({ csp: {}, prefersBorder: true });
    expect(page?.text.startsWith("<!DOCTYPE html>")).toBe(true);
    // One self-contained file that reaches nothing outside, and puts data on the page as text.
    expect(page?.text).not.toMatch(
      /(https?:)?\/\/[a-z0-9.-]+\.[a-z]{2,}|\bsrc\s*=|\bhref\s*=|@import|url\(/i,
    );
    expect(page?.text).not.toMatch(
      /innerHTML|outerHTML|insertAdjacentHTML|document\.write|DOMParser|srcdoc/,
    );
    expect(page?.text).toContain('"ui/open-link"');
    expect(page?.text).toContain('"zitadel_approval_status"');
  });

  it("answers the view's status call by reading the decision for the caller", async () => {
    const project = fakeProject({
      decisions: () =>
        Response.json({
          decision_id: "dec_1",
          decision: "ask",
          status: "allowed",
          rule: "medium",
          caller: { user_id: "user_1", client_id: "cli_agent" },
          approval: { url: "https://auth.shop.test/approvals/apr_1", required: 1, given: 1 },
        }),
    });
    const zitadel = createZitadelResource({
      issuer: project.issuer,
      resource: project.resource,
      clientId: "cli_backend",
      clientSecret: "s3cret",
    });
    const handler = zitadelMcp(zitadel).handler(
      () => new McpServer({ name: "shop", version: "1.0.0" }),
    );

    const result = await rpc(handler, project.resource, project.token(), "tools/call", {
      name: "zitadel_approval_status",
      arguments: { decision_id: "dec_1" },
    });

    expect(result.isError).toBeUndefined();
    expect(result.structuredContent).toEqual({
      decisionId: "dec_1",
      status: "allowed",
      rule: "medium",
      required: 1,
      given: 1,
    });
  });

  it("answers a denial as an error result naming the rule", async () => {
    const { project, handler } = shop();

    const answer = await toolResult(
      await handler(call(project.resource, project.token(), "refund", { amount: 6000 })),
    );

    expect(answer).toEqual({ text: expect.stringContaining("rule too_much"), isError: true });
  });
});
