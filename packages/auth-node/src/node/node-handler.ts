/// <reference types="node" />
import type { IncomingMessage, ServerResponse } from "node:http";
import { Readable } from "node:stream";
import { pipeline } from "node:stream/promises";

import {
  hasCaller,
  keepCaller,
  wrap,
  type ZitadelGuard,
  type ZitadelGuardContext,
} from "../guard/guard.ts";
import { ownerOf, type ZitadelGuardParts } from "../guard/guards.ts";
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

// A `Host` with a path, a query or a user in it would change the path that
// guards check a proof against.
function badHost(incoming: Incoming): boolean {
  const host = incoming.headers.host;
  return host !== undefined && !/^[^\s/?#\\@]+$/.test(host);
}

function toRequest(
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
  const target = incoming.originalUrl ?? incoming.url ?? "/";
  const url = new URL(target.startsWith("/") ? `${origin}${target}` : origin);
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

function aborter(outgoing: ServerResponse): AbortSignal {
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
    if (badHost(incoming)) {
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

// The body of the message, read only when a guard asks for it.
function lazyBody(incoming: Incoming, chunks: Uint8Array[]): ReadableStream {
  let source: AsyncIterator<Uint8Array> | undefined;
  return new ReadableStream(
    {
      async pull(controller) {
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
    let context: ZitadelGuardContext | undefined;
    const pass = async (_request: Request, found: ZitadelGuardContext): Promise<Response> => {
      context = found;
      return new Response(null);
    };
    if (badHost(incoming)) {
      outgoing.writeHead(400).end();
      return;
    }
    void (async () => {
      // One request for all steps, so that a session is opened and renewed once.
      let request = requests.get(incoming);
      if (request === undefined || request.bodyUsed) {
        const used = request;
        request = toRequest(incoming, aborter(outgoing), lazyBody(incoming, chunks));
        if (used !== undefined) {
          keepCaller(used, request);
        }
        requests.set(incoming, request);
      }
      const response = await ("decide" in step
        ? wrap(step, pass)(request)
        : step.handle(request, pass));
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
      // A later step that names no checked caller never replaces one.
      const approver = approvers.get(incoming);
      const another = !("decide" in step) && approver && !step.opens(approver.sessions);
      const replaces =
        "decide" in step ? context.principal !== undefined : another || !hasCaller(request);
      const owner = "decide" in step && context.principal ? ownerOf(step) : undefined;
      if (owner !== undefined && approver === undefined) {
        approvers.set(incoming, owner);
      }
      if (replaces || !contexts.has(incoming)) {
        contexts.set(incoming, context);
      }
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
