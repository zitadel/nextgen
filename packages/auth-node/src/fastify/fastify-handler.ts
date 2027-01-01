import type { FastifyReply, FastifyRequest } from "fastify";

import type { ZitadelGuard, ZitadelGuardContext } from "../guard/guard.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { badHost, decideStep, keepStep, nodeContext } from "../node/node-handler.ts";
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

async function send(reply: FastifyReply, response: Response): Promise<FastifyReply> {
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
  return reply.send(Buffer.from(await response.arrayBuffer()));
}

/**
 * A guard or the session middleware as a Fastify `preHandler` hook. A step that
 * refuses or redirects sends its answer, and one that proceeds lets the route
 * run. {@link fastifyContext} gives the session and the caller to the route.
 *
 * Fastify has read the body before a `preHandler` runs, so a guard that reads
 * the body cannot be used here, and {@link toFastifyHook} throws for one. A
 * guard that fails answers 500 without the reason, as {@link toNodeMiddleware} does.
 *
 * @example
 * ```ts
 * app.get("/orders", { preHandler: toFastifyHook(auth.guards.login()) }, async (request) => {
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
    if (badHost(incoming)) {
      return reply.code(400).send();
    }
    let decided: Awaited<ReturnType<typeof decideStep>>;
    try {
      decided = await decideStep(incoming, reply.raw, step, () => undefined);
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
