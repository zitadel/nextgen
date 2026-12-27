// A to-do list as an MCP server. The login server says who calls, and the gate of the
// library asks OpenFGA through AuthZEN what the caller may do.
import { createServer as createHttpServer } from "node:http";

import { createMcpHandler, McpServer } from "@modelcontextprotocol/server";
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { coaz, ZitadelAuthZenDecider } from "@zitadel/auth/authzen";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { caller, rule, ZitadelMcpGate } from "@zitadel/auth/mcp";
import { toNodeHandler } from "@zitadel/auth/node";
import { z } from "zod";

// The address is the same for the demo server of every language.
const resource = "http://localhost:3002/mcp";

// The to-dos live as long as the process, not as long as one MCP server.
const lists = new Map([
  ["groceries", [{ id: "g1", title: "Buy milk" }]],
  ["work", [{ id: "w1", title: "Write the report" }]],
]);
let added = 0;

const text = (value: string) => ({ content: [{ type: "text" as const, text: value }] });

const listId = z.string().describe("the ID of the list");

// Asks whether the caller has the permission on the list of the call.
const onList = (action: string) =>
  coaz({
    evaluation: {
      action: { name: action },
      resource: { type: "list", id: "$params.arguments.listId" },
    },
  });

function createServer(): McpServer {
  const server = new McpServer({ name: "todo-demo", version: "1" });
  server.registerTool("whoami", { description: "Says who you are." }, (ctx) =>
    text(caller(ctx)?.id ?? ""),
  );
  server.registerTool(
    "list_todos",
    { description: "Lists the to-dos of all lists.", _meta: rule({ scopes: ["todos:read"] }) },
    () =>
      text(
        [...lists]
          .flatMap(([name, todos]) => todos.map(({ id, title }) => `${name} ${id} ${title}`))
          .join("\n"),
      ),
  );
  server.registerTool(
    "add_todo",
    {
      description: "Adds a to-do. Editors of the list can do this.",
      inputSchema: z.object({ listId, title: z.string().describe("what there is to do") }),
      _meta: onList("can_add_todo"),
    },
    (input) => {
      const todos = lists.get(input.listId);
      if (todos === undefined) {
        throw new Error(`there is no list ${input.listId}`);
      }
      added += 1;
      todos.push({ id: `todo-${added}`, title: input.title });
      return text(`added todo-${added} to ${input.listId}`);
    },
  );
  server.registerTool(
    "delete_todo",
    {
      description: "Deletes a to-do. Owners of the list can do this.",
      inputSchema: z.object({
        listId,
        todoId: z.string().describe("the ID of the to-do in that list"),
      }),
      _meta: onList("can_delete_todo"),
    },
    (input) => {
      // The gate only checked the list, so a to-do of another list must not be found.
      const todos = lists.get(input.listId) ?? [];
      const at = todos.findIndex((todo) => todo.id === input.todoId);
      if (at < 0) {
        throw new Error(`to-do ${input.todoId} is not in list ${input.listId}`);
      }
      todos.splice(at, 1);
      return text(`deleted ${input.todoId} from ${input.listId}`);
    },
  );
  return server;
}

const endpoint = process.env.AUTHZEN_ENDPOINT;
if (!endpoint) {
  throw new Error("AUTHZEN_ENDPOINT is not set");
}
const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
// A direct call to OpenFGA needs encoded IDs.
const decider = new ZitadelAuthZenDecider(auth, {
  endpoint,
  idEncoding: "openfga",
  timeoutMs: 3000,
});
const gate = new ZitadelMcpGate(auth, createMcpHandler(createServer), {
  resourceUrl: ZitadelResourceUrl.from(resource),
  coaz: decider,
  // A client sees the tools before the login. Each call is still checked.
  visibleToEveryone: true,
});

const handle = toNodeHandler((request) => {
  const { pathname } = new URL(request.url);
  return pathname === "/mcp" || pathname.startsWith("/.well-known/")
    ? gate.fetch(request)
    : Promise.resolve(new Response(null, { status: 404 }));
});
createHttpServer(handle).listen(3002, "localhost", () => console.log(`listening on ${resource}`));
