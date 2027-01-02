import { createServer, STATUS_CODES } from "node:http";

import { ZitadelAuth, ZitadelAuthConfig } from "@zitadel/auth";
import { wrap, type ZitadelGuard, type ZitadelGuardContext } from "@zitadel/auth/guard";
import {
  ZitadelAudience,
  ZitadelResourceUrl,
  ZitadelRole,
  ZitadelScope,
} from "@zitadel/auth/identifier";
import { toNodeHandler } from "@zitadel/auth/node";

type Handler = (request: Request, context: ZitadelGuardContext) => Promise<Response>;

const origin = process.env.APP_ORIGIN || "http://localhost:3000";
const base = new URL(origin);
const config = ZitadelAuthConfig.fromEnv(process.env);
if (config.clientId === undefined) {
  throw new Error("ZITADEL_CLIENT_ID is not set.");
}
const auth = new ZitadelAuth(config);
const routes = auth.routes();
const audience = ZitadelAudience.from(config.clientId);
const apiAddress = ZitadelResourceUrl.from(new URL("/api", origin).href);
const todos = auth.resource(apiAddress, {
  audiences: [audience],
  scopes: [ZitadelScope.from("todos:read")],
});
const admin = auth.resource(apiAddress, {
  audiences: [audience],
  roles: [ZitadelRole.from("admin")],
});
const reports = auth.guards.role(ZitadelRole.from("admin"));
const apiMetadataPath = "/.well-known/oauth-protected-resource/api";

function protect(guard: ZitadelGuard, handler: Handler): (request: Request) => Promise<Response> {
  const guarded = wrap(guard, handler);
  return async (request) => {
    const answer = await guarded(request);
    if (answer.status < 400) {
      return answer;
    }
    return refused(request, answer);
  };
}

function refused(request: Request, answer: Response): Response {
  const { status } = answer;
  const message = refusalMessage(status);
  const headers = new Headers(answer.headers);
  if (new URL(request.url).pathname.startsWith("/api/")) {
    return Response.json({ status, message }, { status, headers });
  }
  headers.set("content-type", "text/html; charset=utf-8");
  const body = `<p>${escapeHtml(message)}</p>\n<p><a href="/">Back to the start</a></p>`;
  return new Response(page(STATUS_CODES[status] ?? "", body), { status, headers });
}

function refusalMessage(status: number): string {
  if (status === 401) {
    return "Send a valid bearer token to use this route.";
  }
  if (status === 403) {
    return "Your token does not have the scope or role that this route needs.";
  }
  return "The server could not check your access. Try again later.";
}

function html(status: number, title: string, body: string): Response {
  return new Response(page(title, body), {
    status,
    headers: { "content-type": "text/html; charset=utf-8" },
  });
}

function page(title: string, body: string): string {
  const escaped = escapeHtml(title);
  return `<!doctype html>\n<meta charset="utf-8">\n<title>${escaped}</title>\n<h1>${escaped}</h1>\n${body}\n`;
}

function escapeHtml(text: string): string {
  return text
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

function notFound(): Response {
  return new Response("404 page not found\n", {
    status: 404,
    headers: { "content-type": "text/plain; charset=utf-8" },
  });
}

const home = protect(auth.guards.login(), async (_request, { session }) => {
  return html(
    200,
    "Signed in",
    `<p>Hello ${escapeHtml(session?.userId ?? "")}.</p>\n` +
      `<form method="post" action="/auth/logout"><button type="submit">Sign out</button></form>`,
  );
});

const listTodos = protect(todos.guard(), async (_request, { principal }) => {
  return Response.json({
    caller: principal?.id ?? "",
    todos: ["Write the report", "Review the pull request"],
  });
});

const adminOnly = protect(admin.guard(), async (_request, { principal }) => {
  return Response.json({ caller: principal?.id ?? "", role: "admin" });
});

const reportsPage = protect(reports, async (_request, { principal }) => {
  return html(200, "Reports", `<p>Reports for ${escapeHtml(principal?.id ?? "")}.</p>`);
});

const pages = new Map<string, (request: Request) => Promise<Response>>([
  ["/", home],
  ["/api/todos", listTodos],
  ["/api/admin", adminOnly],
  ["/reports", reportsPage],
]);

async function route(request: Request): Promise<Response> {
  const { pathname } = new URL(request.url);
  if (pathname.startsWith("/auth/")) {
    return routes(request);
  }
  if (request.method !== "GET") {
    return notFound();
  }
  if (pathname === apiMetadataPath) {
    return todos.document.toResponse();
  }
  const handlerFor = pages.get(pathname);
  if (handlerFor === undefined) {
    return notFound();
  }
  return handlerFor(request);
}

createServer(toNodeHandler(route)).listen(
  Number(base.port || (base.protocol === "https:" ? 443 : 80)),
  base.hostname,
);
