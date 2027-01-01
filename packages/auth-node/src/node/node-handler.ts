/// <reference types="node" />
import type { IncomingMessage, ServerResponse } from "node:http";
import { Readable } from "node:stream";
import { pipeline } from "node:stream/promises";

import { keepCaller, wrap, type ZitadelGuard, type ZitadelGuardContext } from "../guard/guard.ts";
import { finderOf, type ZitadelGuardParts } from "../guard/guards.ts";
import type { ZitadelSessionMiddleware } from "../middleware/middleware.ts";

const sockets = new WeakMap<Request, string>();

// An incoming message as Express and Connect extend it.
type Incoming = IncomingMessage & {
  // The whole target, where `url` is relative to the mount path.
  readonly originalUrl?: string;
  body?: unknown;
  _body?: boolean;
};

const contexts = new WeakMap<IncomingMessage, ZitadelGuardContext>();
const requests = new WeakMap<IncomingMessage, Request>();
const approvers = new WeakMap<IncomingMessage, ZitadelGuardParts>();

/**
 * Whether a message is not one that the adapters serve: a `Host` with a path, a query
 * or a user in it, which would change the path that guards check a proof against, or
 * a target that is not in origin form, such as an absolute URL.
 *
 * @internal
 */
export function malformed(incoming: Incoming): boolean {
  const host = incoming.headers.host;
  const target = incoming.originalUrl ?? incoming.url ?? "/";
  return (host !== undefined && !/^[^\s/?#\\@]+$/.test(host)) || !target.startsWith("/");
}

/**
 * The Fetch request of an incoming message, whose body is `body`.
 *
 * @internal
 */
export function toRequest(
  incoming: Incoming,
  signal: AbortSignal,
  body: ReadableStream | undefined,
): Request {
  const encrypted = (incoming.socket as { encrypted?: boolean }).encrypted === true;
  const headers = new Headers();
  for (let index = 0; index < incoming.rawHeaders.length; index += 2) {
    const name = incoming.rawHeaders[index] as string;
    if (!name.startsWith(":")) {
      headers.append(name, incoming.rawHeaders[index + 1] as string);
    }
  }
  const origin = `${encrypted ? "https" : "http"}://${headers.get("host") ?? "localhost"}`;
  // Joined as text, so that a target such as `//evil.example` stays a path.
  const url = new URL(`${origin}${incoming.originalUrl ?? incoming.url ?? "/"}`);
  const bodiless = incoming.method === "GET" || incoming.method === "HEAD";
  const request = new Request(url, {
    method: incoming.method ?? "GET",
    headers,
    signal,
    ...(!bodiless && body !== undefined && { body, duplex: "half" }),
  });
  if (incoming.socket.remoteAddress !== undefined) {
    sockets.set(request, incoming.socket.remoteAddress);
    // The hosted proxy tells ZITADEL the address of the browser.
    Object.defineProperty(request, Symbol.for("zitadel.auth.peer"), {
      // A dual-stack listener names an IPv4 peer in its IPv6 form.
      value: incoming.socket.remoteAddress?.replace(/^::ffff:(?=\d+\.)/, ""),
    });
  }
  return request;
}

async function write(response: Response, outgoing: ServerResponse): Promise<void> {
  outgoing.statusCode = response.status;
  outgoing.setHeaders(response.headers);
  const cookies = response.headers.getSetCookie();
  if (cookies.length > 0) {
    outgoing.setHeader("set-cookie", cookies);
  }
  if (response.body === null) {
    outgoing.end();
    return;
  }
  // Cancels the body when the client leaves, such as from an event stream.
  const body = response.body as Parameters<typeof Readable.fromWeb>[0];
  await pipeline(Readable.fromWeb(body), outgoing);
}

/**
 * The signal that aborts when the client leaves.
 *
 * @internal
 */
export function aborter(outgoing: ServerResponse): AbortSignal {
  const aborted = new AbortController();
  outgoing.on("close", () => aborted.abort());
  return aborted.signal;
}

/**
 * Serves a Fetch handler from a Node HTTP server. Express and Connect can mount
 * it at a path.
 *
 * @example
 * ```ts
 * createServer(toNodeHandler(auth.routes())).listen(3000);
 * ```
 */
export function toNodeHandler(
  handler: (request: Request) => Promise<Response>,
): (incoming: IncomingMessage, outgoing: ServerResponse) => void {
  return (incoming, outgoing) => {
    if (malformed(incoming)) {
      outgoing.writeHead(400).end();
      return;
    }
    void (async () => {
      const body = Readable.toWeb(incoming) as ReadableStream;
      const request = toRequest(incoming, aborter(outgoing), body);
      await write(await handler(request), outgoing);
    })().catch(() => {
      // The reason stays on the server.
      if (!outgoing.headersSent) {
        outgoing.statusCode = 500;
      }
      outgoing.end();
    });
  };
}

function parsedBytes(body: unknown): Uint8Array | undefined {
  if (body instanceof Uint8Array) {
    return body;
  }
  return typeof body === "string" ? new TextEncoder().encode(body) : undefined;
}

/**
 * The body of a message for a guard that asks for it. When the adapter cannot give
 * the body, because it is absent or already read, the stream fails, so that a guard
 * never sees an empty body.
 *
 * @internal
 */
export function unreadBody(incoming: Incoming | undefined, chunks: Uint8Array[]): ReadableStream {
  let source: AsyncIterator<Uint8Array> | undefined;
  return new ReadableStream(
    {
      async pull(controller) {
        if (incoming === undefined) {
          controller.error(new Error("The body of the request is not available."));
          return;
        }
        if (incoming.readableEnded) {
          const parsed = parsedBytes(incoming.body);
          if (parsed === undefined) {
            controller.error(new Error("The body of the request is not available."));
            return;
          }
          controller.enqueue(parsed);
          controller.close();
          return;
        }
        source ??= incoming[Symbol.asyncIterator]();
        const { done, value } = await source.next();
        if (done) {
          controller.close();
          return;
        }
        chunks.push(value);
        controller.enqueue(new Uint8Array(value));
      },
    },
    { highWaterMark: 0 },
  );
}

/**
 * The one request of a message for all of its steps, so that a session is opened and renewed once.
 *
 * @internal
 */
function stepRequest(
  incoming: Incoming,
  outgoing: ServerResponse,
  body: () => ReadableStream | undefined,
): Request {
  let request = requests.get(incoming);
  if (request === undefined || request.bodyUsed) {
    const used = request;
    request = toRequest(incoming, aborter(outgoing), body());
    if (used !== undefined) {
      keepCaller(used, request);
    }
    requests.set(incoming, request);
  }
  return request;
}

/**
 * Runs one step for a message. The context is set when the step proceeds.
 *
 * @internal
 */
export async function decideStep(
  incoming: Incoming,
  outgoing: ServerResponse,
  step: ZitadelGuard | ZitadelSessionMiddleware,
  body: () => ReadableStream | undefined,
): Promise<{ readonly response: Response; readonly context: ZitadelGuardContext | undefined }> {
  let context: ZitadelGuardContext | undefined;
  const pass = async (_request: Request, found: ZitadelGuardContext): Promise<Response> => {
    context = found;
    return new Response(null);
  };
  const request = stepRequest(incoming, outgoing, body);
  const response = await ("decide" in step
    ? wrap(step, pass)(request)
    : step.handle(request, pass));
  return { response, context };
}

/**
 * Keeps the context that a step that proceeded found, for the handler and the steps after it.
 *
 * @internal
 */
export function keepStep(
  incoming: Incoming,
  step: ZitadelGuard | ZitadelSessionMiddleware,
  context: ZitadelGuardContext,
): void {
  const approver = approvers.get(incoming);
  const another = !("decide" in step) && approver && !step.opens(approver.sessions);
  const owner =
    "decide" in step && context.principal ? finderOf(step, context.principal) : undefined;
  if (owner !== undefined && approver === undefined) {
    approvers.set(incoming, owner);
  }
  const kept = another ? undefined : contexts.get(incoming);
  contexts.set(incoming, {
    ...context,
    principal: kept?.principal ?? context.principal,
    session: kept?.session ?? context.session,
  });
}

/**
 * A guard or the session middleware as an Express or Connect middleware. It
 * calls `next` when the request can go on, and answers it otherwise.
 *
 * A guard that reads the body, such as a signature check, leaves it as a
 * `Buffer` in `req.body`.
 *
 * @example
 * ```ts
 * app.get("/orders", toNodeMiddleware(auth.guards.login()), (req, res) => {
 *   res.send(nodeContext(req)?.session?.userId);
 * });
 * ```
 */
export function toNodeMiddleware(
  step: ZitadelGuard | ZitadelSessionMiddleware,
): (incoming: IncomingMessage, outgoing: ServerResponse, next: (error?: unknown) => void) => void {
  return (incoming: Incoming, outgoing, next) => {
    const chunks: Uint8Array[] = [];
    if (malformed(incoming)) {
      outgoing.writeHead(400).end();
      return;
    }
    void (async () => {
      const { response, context } = await decideStep(incoming, outgoing, step, () =>
        unreadBody(incoming, chunks),
      );
      if (context === undefined) {
        await write(response, outgoing);
        return;
      }
      const set = [outgoing.getHeader("set-cookie") ?? []].flat();
      for (const cookie of response.headers.getSetCookie()) {
        if (!set.includes(cookie)) {
          outgoing.appendHeader("set-cookie", cookie);
        }
      }
      if (chunks.length > 0) {
        incoming.body = Buffer.concat(chunks);
        // The parsers of Express then leave the request as it is.
        incoming._body = true;
      }
      keepStep(incoming, step, context);
      next();
    })().catch(next);
  };
}

/**
 * The session and the caller that {@link toNodeMiddleware} found.
 *
 * @example
 * ```ts
 * const userId = nodeContext(req)?.session?.userId;
 * ```
 */
export function nodeContext(incoming: IncomingMessage): ZitadelGuardContext | undefined {
  return contexts.get(incoming);
}

/**
 * The address of the peer of a request that {@link toNodeHandler} built.
 *
 * @example
 * ```ts
 * const address = nodeClientAddress(request);
 * ```
 */
export function nodeClientAddress(request: Request): string | undefined {
  return sockets.get(request);
}
