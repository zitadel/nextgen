/**
 * The harness's own line to the live server: the MCP endpoint, called with a
 * project's secret, exactly as an agent calls it, plus the few plain HTTP
 * calls MCP has no tool for (creating a project on a local server, probing a
 * runtime route). Every outcome a stage is judged on is read through here.
 */
export interface ToolAnswer {
  readonly ok: boolean;
  /** The tool's structured answer, or its text parsed as JSON. */
  readonly json: unknown;
  readonly text: string;
}

export interface Zitadel {
  readonly url: string;
  readonly mcpUrl: string;
  tools(secret: string): Promise<ReadonlyArray<string>>;
  call(secret: string, tool: string, args?: Readonly<Record<string, unknown>>): Promise<ToolAnswer>;
  createProject(
    name: string,
    origins: ReadonlyArray<string>,
  ): Promise<{ readonly id: string; readonly secret: string }>;
  /** A plain call to the HTTP API with a project's secret, for what MCP would ask a person about first. */
  http(
    secret: string,
    method: string,
    path: string,
    body?: unknown,
  ): Promise<{ status: number; json: unknown }>;
  /** The status a route answers an unauthenticated request with. */
  status(method: string, path: string): Promise<number>;
}

interface RpcAnswer {
  readonly result?: {
    readonly content?: ReadonlyArray<{ readonly type: string; readonly text?: string }>;
    readonly structuredContent?: unknown;
    readonly isError?: boolean;
    readonly tools?: ReadonlyArray<{ readonly name: string }>;
  };
  readonly error?: { readonly message: string };
}

const parsed = (text: string): unknown => {
  try {
    return JSON.parse(text);
  } catch {
    return text;
  }
};

/** The JSON-RPC answer of a response that came as JSON or as server-sent events. */
async function rpcAnswer(response: Response): Promise<RpcAnswer> {
  const text = await response.text();
  if (text.trimStart().startsWith("{")) {
    return JSON.parse(text) as RpcAnswer;
  }
  const data = text
    .split("\n")
    .filter((line) => line.startsWith("data:"))
    .map((line) => line.slice(5).trim())
    .at(-1);
  if (data === undefined) {
    throw new Error(
      `MCP answered ${response.status} without a JSON-RPC message: ${text.slice(0, 300)}`,
    );
  }
  return JSON.parse(data) as RpcAnswer;
}

export function createZitadel(url: string, doFetch: typeof fetch = fetch): Zitadel {
  const base = url.replace(/\/+$/, "");
  const mcpUrl = `${base}/api/v1/mcp`;
  let id = 0;

  const rpc = async (secret: string, method: string, params: unknown): Promise<RpcAnswer> => {
    const response = await doFetch(mcpUrl, {
      method: "POST",
      headers: {
        authorization: `Bearer ${secret}`,
        "content-type": "application/json",
        accept: "application/json, text/event-stream",
        "mcp-protocol-version": "2025-06-18",
      },
      body: JSON.stringify({ jsonrpc: "2.0", id: ++id, method, params }),
    });
    if (!response.ok) {
      throw new Error(
        `MCP ${method} answered ${response.status}: ${(await response.text()).slice(0, 300)}`,
      );
    }
    return rpcAnswer(response);
  };

  return {
    url: base,
    mcpUrl,

    async tools(secret) {
      const answer = await rpc(secret, "tools/list", {});
      return (answer.result?.tools ?? []).map((tool) => tool.name);
    },

    async call(secret, tool, args = {}) {
      const answer = await rpc(secret, "tools/call", { name: tool, arguments: args });
      if (answer.error) {
        return { ok: false, json: { error: answer.error.message }, text: answer.error.message };
      }
      const text = (answer.result?.content ?? []).map((block) => block.text ?? "").join("\n");
      return {
        ok: answer.result?.isError !== true,
        json: answer.result?.structuredContent ?? parsed(text),
        text,
      };
    },

    async createProject(name, origins) {
      const response = await doFetch(`${base}/api/v1/projects`, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({
          name,
          origins: origins.map((pattern) => ({ pattern, kind: "primary" })),
        }),
      });
      if (!response.ok) {
        throw new Error(
          `creating a project answered ${response.status}: ${(await response.text()).slice(0, 300)}`,
        );
      }
      const body = (await response.json()) as { id: string; project_secret: string };
      return { id: body.id, secret: body.project_secret };
    },

    async http(secret, method, path, body) {
      const response = await doFetch(`${base}/api/v1${path}`, {
        method,
        headers: {
          authorization: `Bearer ${secret}`,
          ...(body === undefined ? {} : { "content-type": "application/json" }),
        },
        ...(body === undefined ? {} : { body: JSON.stringify(body) }),
      });
      return { status: response.status, json: parsed(await response.text()) };
    },

    async status(method, path) {
      const response = await doFetch(`${base}${path}`, { method, redirect: "manual" });
      await response.body?.cancel();
      return response.status;
    },
  };
}
