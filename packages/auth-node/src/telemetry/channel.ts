import type * as Channels from "node:diagnostics_channel";

/**
 * The channel of cache lookups and of values that a replay guard saw before.
 */
export const cacheChannel = "zitadel.cache";

/**
 * What one operation publishes. The operation adds its attributes while it runs.
 */
export interface ZitadelOperation {
  readonly attributes: Record<string, unknown>;
}

/**
 * The channels of Node, Bun and Deno. A runtime without them, such as Workers
 * without `nodejs_compat`, publishes nothing.
 *
 * @example
 * ```ts
 * diagnostics().subscribe(handlers);
 * ```
 */
export function diagnostics(): typeof Channels | undefined {
  return globalThis.process?.getBuiltinModule?.("node:diagnostics_channel");
}

/**
 * Runs an operation and publishes it on the tracing channel of its name, when
 * something listens.
 *
 * @example
 * ```ts
 * await observe("token.verify", {}, work);
 * ```
 */
export function observe<T>(
  operation: string,
  attributes: Record<string, unknown>,
  work: (attributes: Record<string, unknown>) => Promise<T>,
): Promise<T> {
  const channel = diagnostics()?.tracingChannel<string, ZitadelOperation>(operation);
  return channel?.hasSubscribers
    ? channel.tracePromise(() => work(attributes), { attributes })
    : work(attributes);
}

/**
 * Publishes one cache event.
 *
 * @example
 * ```ts
 * publishCache("get", true);
 * ```
 */
export function publishCache(kind: string, result: "hit" | "miss" | "repeated"): void {
  const channel = diagnostics()?.channel(cacheChannel);
  if (channel?.hasSubscribers) {
    channel.publish({ kind, result });
  }
}

/**
 * The attribute of the server of an operation: its host name only.
 *
 * @example
 * ```ts
 * const attributes = server(url);
 * ```
 */
export function server(address: string): Record<string, string> {
  const host = URL.parse(address)?.hostname;
  return host === undefined ? {} : { "server.address": host };
}
