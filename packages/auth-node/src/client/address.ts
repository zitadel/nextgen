/// <reference types="node" />
// The built-in modules are read at call time, so that runtimes without them can
// still load this file.
import { ZitadelAuthError } from "../failure/failure.ts";

// The IPv4 ranges that are not on the public internet, as address and prefix
// length, from the special-purpose registry of IANA.
const special: readonly (readonly [string, number])[] = [
  ["0.0.0.0", 8],
  ["10.0.0.0", 8],
  ["100.64.0.0", 10],
  ["127.0.0.0", 8],
  ["169.254.0.0", 16],
  ["172.16.0.0", 12],
  ["192.0.0.0", 24],
  ["192.0.2.0", 24],
  ["192.88.99.0", 24],
  ["192.168.0.0", 16],
  ["198.18.0.0", 15],
  ["198.51.100.0", 24],
  ["203.0.113.0", 24],
  // Multicast, and the reserved addresses with the broadcast address.
  ["224.0.0.0", 3],
];

function ipv4(text: string): number | undefined {
  const parts = text.split(".");
  if (parts.length !== 4 || !parts.every((part) => /^\d{1,3}$/.test(part) && Number(part) < 256)) {
    return undefined;
  }
  return parts.reduce((value, part) => value * 256 + Number(part), 0);
}

/**
 * The first two groups of an IPv6 address, or `undefined` if the text is not one.
 */
function ipv6Start(text: string): readonly [number, number] | undefined {
  // The URL parser writes every IPv6 address in one form.
  const host = /^[0-9a-f:.]+$/i.test(text) ? URL.parse(`http://[${text}]`)?.hostname : undefined;
  if (host === undefined) {
    return undefined;
  }
  const [first, second] = host.slice(1, -1).split(":");
  return [Number.parseInt(first || "0", 16), Number.parseInt(second || "0", 16)];
}

/**
 * Whether an address is not a public one: loopback, private, link-local,
 * carrier, multicast, reserved, or a form that carries another address, such as
 * 6to4 and NAT64. A text that is not an address counts as private.
 *
 * @example
 * ```ts
 * isPrivateAddress("10.0.0.1"); // true
 * ```
 */
export function isPrivateAddress(address: string): boolean {
  const four = ipv4(address);
  if (four !== undefined) {
    return special.some(([start, length]) => {
      const size = 2 ** (32 - length);
      return Math.floor(four / size) === Math.floor((ipv4(start) as number) / size);
    });
  }
  const six = ipv6Start(address);
  if (six === undefined) {
    return true;
  }
  const [first, second] = six;
  // Only 2000::/3 is public, without protocol assignments with Teredo
  // (2001::/23), documentation (2001:db8::/32, 3fff::/20) and 6to4 (2002::/16).
  return (
    first < 0x2000 ||
    first > 0x3fff ||
    (first === 0x2001 && (second < 0x200 || second === 0xdb8)) ||
    first === 0x2002 ||
    (first === 0x3fff && second < 0x1000)
  );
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
