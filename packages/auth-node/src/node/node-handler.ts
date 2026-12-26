/// <reference types="node" />
import type { IncomingMessage, ServerResponse } from "node:http";
import { Readable } from "node:stream";
import { pipeline } from "node:stream/promises";

const sockets = new WeakMap<Request, string>();

/**
 * Serves a Fetch handler from a Node HTTP server.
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
    const aborted = new AbortController();
    outgoing.on("close", () => aborted.abort());
    void (async () => {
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
      const target = incoming.url ?? "/";
      const url = new URL(target.startsWith("/") ? `${origin}${target}` : origin);
      const bodiless = incoming.method === "GET" || incoming.method === "HEAD";
      const request = new Request(url, {
        method: incoming.method ?? "GET",
        headers,
        signal: aborted.signal,
        ...(!bodiless && { body: Readable.toWeb(incoming) as ReadableStream, duplex: "half" }),
      });
      if (incoming.socket.remoteAddress !== undefined) {
        sockets.set(request, incoming.socket.remoteAddress);
      }
      const response = await handler(request);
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
    })().catch(() => {
      // The reason stays on the server.
      if (!outgoing.headersSent) {
        outgoing.statusCode = 500;
      }
      outgoing.end();
    });
  };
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
