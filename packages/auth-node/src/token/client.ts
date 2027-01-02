import type { ZitadelProofSender } from "../proof/signature.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { isSecureUrl } from "../metadata/metadata.ts";
import type { ZitadelTokenSource } from "./token.ts";

// A stream can only be read once.
function replayable(input: Parameters<typeof fetch>[0], init: RequestInit | undefined): boolean {
  const body = init?.body;
  if (body === undefined || body === null) {
    return !(input instanceof Request) || input.body === null;
  }
  return !(body instanceof ReadableStream);
}

// The answer use_dpop_nonce of an API, RFC 9449 section 9.
function asksForNonce(response: Response): boolean {
  return (
    response.status === 401 &&
    response.headers.has("dpop-nonce") &&
    /(?:^|[ ,])error=(?:"use_dpop_nonce"|use_dpop_nonce(?![\w-]))/.test(
      response.headers.get("www-authenticate") ?? "",
    )
  );
}

/**
 * A `fetch` that adds the token and its proof. The token goes only to the
 * allowed origins: the given ones, or else the origin of the first call. A
 * request to another origin is sent without it. With DPoP, a request that the
 * server answers with `use_dpop_nonce` is sent once more, unless its body is a
 * stream.
 *
 * @throws ZitadelAuthError `config_invalid` for an allowed origin over plain
 * `http` that is not on a loopback host.
 * @example
 * ```ts
 * const api = authorizedFetch(source, { origins: ["https://orders.example.com"] });
 * await api("https://orders.example.com/orders");
 * ```
 */
export function authorizedFetch(
  source: ZitadelTokenSource,
  options: {
    readonly proof?: ZitadelProofSender | undefined;
    readonly origins?: readonly string[] | undefined;
    readonly fetch?: typeof fetch | undefined;
  } = {},
): typeof fetch {
  const allowed = new Set(options.origins?.map((origin) => new URL(origin).origin));
  // The last DPoP-Nonce of each origin.
  const nonces = new Map<string, string>();
  return async (input, init) => {
    let request = new Request(input, init);
    const url = new URL(request.url);
    if (allowed.size === 0) {
      allowed.add(url.origin);
    }
    if (!allowed.has(url.origin)) {
      return (options.fetch ?? globalThis.fetch)(request);
    }
    if (!isSecureUrl(request.url)) {
      throw new ZitadelAuthError("config_invalid", { field: "resource" });
    }
    const token = await source.token({ signal: request.signal });
    const proof = options.proof ?? source.proof;
    const send = options.fetch ?? globalThis.fetch;
    // Only a sender of DPoP proofs takes the nonce of a server.
    if (proof !== undefined && "thumbprint" in proof) {
      const again = replayable(input, init) ? () => new Request(input, init) : undefined;
      const attempt = async (from: Request): Promise<Response> => {
        const out = await proof.prove(from, token, nonces.get(url.origin), {
          signal: from.signal,
        });
        const response = await send(new Request(out, { redirect: "error" }));
        const nonce = response.headers.get("dpop-nonce");
        if (nonce) {
          nonces.set(url.origin, nonce);
        }
        return response;
      };
      const response = await attempt(request);
      if (again === undefined || !asksForNonce(response)) {
        return response;
      }
      await response.body?.cancel();
      return attempt(again());
    }
    if (proof === undefined) {
      request.headers.set("authorization", `Bearer ${token.reveal()}`);
    } else {
      request = await proof.prove(request, token, undefined, { signal: request.signal });
    }
    // A redirect could take the token to another origin.
    return send(new Request(request, { redirect: "error" }));
  };
}
