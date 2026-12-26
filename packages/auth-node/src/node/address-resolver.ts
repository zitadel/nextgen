/// <reference types="node" />
// The built-in modules are read at call time, so that runtimes without them can
// still load this file.
import { ZitadelAuthError } from "../failure/failure.ts";

const privateAddress =
  /^(0\.|10\.|127\.|169\.254\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.|::1?$|f[cd][0-9a-f]{2}:|fe[89ab][0-9a-f]:|::ffff:|64:ff9b:)/i;

/**
 * Loopback, private, link-local, carrier and mapped addresses.
 *
 * @example
 * ```ts
 * isPrivateAddress("10.0.0.1"); // true
 * ```
 */
export function isPrivateAddress(address: string): boolean {
  return privateAddress.test(address);
}

function builtin<T>(name: string): T | undefined {
  return globalThis.process?.getBuiltinModule?.(name) as T | undefined;
}

/**
 * The addresses of a host, or `undefined` where the runtime cannot resolve names.
 *
 * @example
 * ```ts
 * const addresses = await resolveHost("example.com");
 * ```
 */
export async function resolveHost(host: string): Promise<readonly string[] | undefined> {
  const dns = builtin<typeof import("node:dns")>("node:dns");
  return dns && (await dns.promises.lookup(host, { all: true })).map((one) => one.address);
}

function toResponse(
  method: string,
  incoming: import("node:http").IncomingMessage,
  Readable: typeof import("node:stream").Readable,
): Response {
  const headers = new Headers();
  for (const [name, values] of Object.entries(incoming.headersDistinct)) {
    for (const value of values ?? []) {
      headers.append(name, value);
    }
  }
  const status = incoming.statusCode ?? 502;
  const empty = method === "HEAD" || [204, 205, 304].includes(status);
  const response = new Response(empty ? null : (Readable.toWeb(incoming) as ReadableStream), {
    status,
    headers,
  });
  if (empty) {
    incoming.resume();
  }
  return response;
}

/**
 * A `fetch` that checks the address that it connects to, so that a name cannot
 * answer with another address between a check and the connection. It follows no
 * redirect. `undefined` where the runtime has no sockets.
 *
 * @example
 * ```ts
 * const response = await checkedFetch(request, allowedHosts);
 * ```
 */
export function checkedFetch(
  refuses: (address: string) => boolean = isPrivateAddress,
): typeof fetch | undefined {
  const http = builtin<typeof import("node:http")>("node:http");
  const https = builtin<typeof import("node:https")>("node:https");
  const dns = builtin<typeof import("node:dns")>("node:dns");
  const stream = builtin<typeof import("node:stream")>("node:stream");
  if (!http || !https || !dns || !stream) {
    return undefined;
  }
  const resolving =
    (seen: () => void): import("node:net").LookupFunction =>
    (host, options, callback) => {
      seen();
      dns.lookup(host, { ...options, all: true }, (error, found) => {
        const [first] = found ?? [];
        if (error || first === undefined || found.some((one) => refuses(one.address))) {
          callback(error ?? new ZitadelAuthError("server_refused", {}), "");
        } else if (options.all) {
          callback(null, found);
        } else {
          callback(null, first.address, first.family);
        }
      });
    };
  return async (input, init) => {
    const request = new Request(input, init);
    const url = new URL(request.url);
    const body = request.body ? new Uint8Array(await request.arrayBuffer()) : undefined;
    request.signal.throwIfAborted();
    const literal = /^[\d.]+$|^\[/.test(url.hostname);
    // A runtime that connects without the lookup would not check the address.
    let looked = false;
    const lookup = resolving(() => {
      looked = true;
    });
    return new Promise<Response>((resolve, reject) => {
      const outgoing = (url.protocol === "http:" ? http : https).request(
        url,
        {
          method: request.method,
          headers: {
            ...Object.fromEntries(request.headers),
            "accept-encoding": "identity",
            ...(body && { "content-length": String(body.byteLength) }),
          },
          // A pooled socket would skip the lookup.
          agent: false,
          lookup,
          signal: request.signal,
        },
        (incoming) => {
          // An error that is thrown here would end the process.
          try {
            if (!looked && !literal) {
              throw new ZitadelAuthError("server_refused", {});
            }
            resolve(toResponse(request.method, incoming, stream.Readable));
          } catch (error) {
            incoming.destroy();
            reject(error);
          }
        },
      );
      outgoing.on("error", (error) => {
        reject(request.signal.aborted ? request.signal.reason : error);
      });
      outgoing.end(body);
    });
  };
}
