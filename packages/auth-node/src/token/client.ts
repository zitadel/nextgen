import type { ZitadelProofSender } from "../proof/signature.ts";
import { ZitadelAuthError } from "../failure/failure.ts";
import { isSecureUrl } from "../metadata/metadata.ts";
import type { ZitadelTokenSource } from "./token.ts";

/**
 * A `fetch` that adds the token and its proof. The token goes only to the
 * allowed origins: the given ones, or else the origin of the first call. A
 * request to another origin is sent without it.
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
    if (proof === undefined) {
      request.headers.set("authorization", `Bearer ${token.reveal()}`);
    } else {
      request = await proof.prove(request, token, undefined, { signal: request.signal });
    }
    // A redirect could take the token to another origin.
    return (options.fetch ?? globalThis.fetch)(new Request(request, { redirect: "error" }));
  };
}
