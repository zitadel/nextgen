import { Readable } from "node:stream";

import type { FastifyInstance, FastifyReply, FastifyRequest } from "fastify";

import type { ZitadelGuard, ZitadelGuardContext } from "../guard/guard.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import {
  aborter,
  decideStep,
  keepStep,
  malformed,
  nodeContext,
  toRequest,
  unreadBody,
} from "../node/node-handler.ts";
import type { ZitadelSessionMiddleware } from "../middleware/middleware.ts";

function addCookies(reply: FastifyReply, cookies: readonly string[]): void {
  if (cookies.length === 0) {
    return;
  }
  const set = [reply.getHeader("set-cookie") ?? []].flat().map(String);
  const added = cookies.filter((cookie) => !set.includes(cookie));
  if (added.length > 0) {
    reply.header("set-cookie", [...set, ...added]);
  }
}

function send(reply: FastifyReply, response: Response): FastifyReply {
  reply.code(response.status);
  response.headers.forEach((value, name) => {
    if (name !== "set-cookie") {
      reply.header(name, value);
    }
  });
  addCookies(reply, response.headers.getSetCookie());
  if (response.body === null) {
    return reply.send();
  }
  return reply.send(Readable.fromWeb(response.body as Parameters<typeof Readable.fromWeb>[0]));
}

/**
 * A guard or the session middleware as a Fastify `onRequest` hook, which runs before
 * Fastify parses the body and validates the request. A step that refuses or redirects
 * sends its answer, and one that proceeds lets the route run. {@link fastifyContext}
 * gives the session and the caller to the route.
 *
 * Fastify has not yet given the body to this hook, so a guard that reads the body, such
 * as a signature check, fails and answers 500 without the reason, and the route does
 * not run. {@link toFastifyHook} refuses at setup a guard that declares `bodyLimit`.
 *
 * @example
 * ```ts
 * app.get("/orders", { onRequest: toFastifyHook(auth.guards.login()) }, async (request) => {
 *   return fastifyContext(request)?.session?.userId;
 * });
 * ```
 */
export function toFastifyHook(
  step: ZitadelGuard | ZitadelSessionMiddleware,
): (request: FastifyRequest, reply: FastifyReply) => Promise<FastifyReply | undefined> {
  if ("decide" in step && step.bodyLimit !== undefined) {
    throw new ZitadelAuthError("config_invalid", { field: "bodyLimit" });
  }
  return async (request, reply) => {
    const incoming = request.raw;
    if (malformed(incoming)) {
      return reply.code(400).send();
    }
    let decided: Awaited<ReturnType<typeof decideStep>>;
    try {
      decided = await decideStep(incoming, reply.raw, step, () => unreadBody(undefined, []));
    } catch {
      return reply.code(500).send();
    }
    const { response, context } = decided;
    if (context === undefined) {
      return send(reply, response);
    }
    response.headers.forEach((value, name) => {
      if (name !== "set-cookie") {
        reply.header(name, value);
      }
    });
    addCookies(reply, response.headers.getSetCookie());
    keepStep(incoming, step, context);
    return undefined;
  };
}

/**
 * The session and the caller that {@link toFastifyHook} found for a request.
 *
 * @example
 * ```ts
 * const userId = fastifyContext(request)?.session?.userId;
 * ```
 */
export function fastifyContext(request: FastifyRequest): ZitadelGuardContext | undefined {
  return nodeContext(request.raw);
}

/**
 * Serves a Fetch handler, such as `auth.routes()` or the endpoint of an MCP server,
 * on the given paths for every method. It registers as an encapsulated plugin. Inside
 * that scope Fastify does not parse the body, so the handler reads the exact bytes,
 * whatever the content type, and the size limit of the handler applies. Other routes
 * of the application keep their parsers. The response streams, so an event stream
 * reaches the client as it is written.
 *
 * @example
 * ```ts
 * await app.register(toFastifyRoutes(auth.routes(), ["/auth/*"]));
 * await app.register(toFastifyRoutes(endpoint.fetch, ["/mcp", "/.well-known/oauth-protected-resource/mcp"]));
 * ```
 */
export function toFastifyRoutes(
  handler: (request: Request) => Promise<Response>,
  paths: readonly string[],
): (scope: FastifyInstance) => void {
  return (scope) => {
    scope.removeAllContentTypeParsers();
    scope.addContentTypeParser("*", (_request, _payload, done) => done(null));
    for (const path of paths) {
      scope.all(path, async (request, reply) => {
        const incoming = request.raw;
        if (malformed(incoming)) {
          return reply.code(400).send();
        }
        let response: Response;
        try {
          response = await handler(
            toRequest(incoming, aborter(reply.raw), Readable.toWeb(incoming) as ReadableStream),
          );
        } catch {
          return reply.code(500).send();
        }
        return send(reply, response);
      });
    }
  };
}
