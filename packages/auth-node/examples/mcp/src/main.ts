import { createServer as createHttpServer } from "node:http";

import { createMcpHandler, McpServer } from "@modelcontextprotocol/server";
import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { ZitadelResourceUrl } from "@zitadel/auth/identifier";
import { caller, scopes, ZitadelMcpEndpoint } from "@zitadel/auth/policy";
import { toNodeHandler } from "@zitadel/auth/node";
import { z } from "zod";

const resource = "http://localhost:3002/mcp";

const lists = new Map([
  ["groceries", [{ id: "g1", title: "Buy milk" }]],
  ["work", [{ id: "w1", title: "Write the report" }]],
]);
let added = 0;

const text = (value: string) => ({ content: [{ type: "text" as const, text: value }] });

const listId = z.string().describe("the ID of the list");

function createServer(): McpServer {
  const server = new McpServer({ name: "todo-demo", version: "1" });
  server.registerTool("whoami", { description: "Says who you are." }, (ctx) =>
    text(caller(ctx)?.id ?? ""),
  );
  server.registerTool(
    "list_todos",
    {
      description: "Lists the to-dos of all lists.",
      _meta: scopes("todos:read"),
    },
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
      description: "Adds a to-do.",
      inputSchema: z.object({ listId, title: z.string().describe("what there is to do") }),
      _meta: scopes("todos:write"),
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
      description: "Deletes a to-do.",
      inputSchema: z.object({
        listId,
        todoId: z.string().describe("the ID of the to-do in that list"),
      }),
      _meta: scopes("todos:delete"),
    },
    (input) => {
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

const auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(process.env));
const mcp = new ZitadelMcpEndpoint(auth, createMcpHandler(createServer), {
  resourceUrl: ZitadelResourceUrl.from(resource),
  visibleToEveryone: true,
});

const handle = toNodeHandler((request) => {
  const { pathname } = new URL(request.url);
  return pathname === "/mcp" || pathname.startsWith("/.well-known/")
    ? mcp.fetch(request)
    : Promise.resolve(new Response(null, { status: 404 }));
});
createHttpServer(handle).listen(3002, "localhost", () => console.log(`listening on ${resource}`));
