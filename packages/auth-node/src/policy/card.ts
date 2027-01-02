import { ZitadelAuthError } from "../failure/failure.ts";

/**
 * Describes a server before a client connects, SEP-2127 (a draft). It never
 * lists tools, prompts or resources.
 */
export interface ZitadelServerCard {
  readonly name: string;
  readonly version: string;
  readonly description: string;
  readonly title?: string | undefined;
  readonly websiteUrl?: URL | undefined;
  readonly repository?: Readonly<Record<string, string>> | undefined;
  readonly icons?: readonly Readonly<Record<string, string>>[] | undefined;
}

/**
 * The protocol versions that the SDK serves.
 */
export const protocolVersions: readonly string[] = ["2026-07-28", "2025-11-25", "2025-06-18"];

function document(value: unknown, type: string): (request: Request) => Promise<Response> {
  const body = JSON.stringify(value);
  return async (request) => {
    if (request.method !== "GET" && request.method !== "HEAD") {
      return new Response(null, { status: 405, headers: { allow: "GET, HEAD" } });
    }
    return new Response(request.method === "HEAD" ? null : body, {
      headers: {
        "content-type": type,
        "access-control-allow-origin": "*",
        "cache-control": "public, max-age=3600",
      },
    });
  };
}

/**
 * The handler of the card of the server at `url`.
 *
 * @throws ZitadelAuthError `config_invalid` without name, version or description.
 * @example
 * ```ts
 * const handle = serverCard(url, { name: "com.example/todos", version: "1.0.0", description: "Todos." });
 * ```
 */
export function serverCard(
  url: string,
  card: ZitadelServerCard,
): (request: Request) => Promise<Response> {
  if (!card.name || !card.version || !card.description) {
    throw new ZitadelAuthError("config_invalid", { field: "serverCard" });
  }
  const { name, version, description, title, websiteUrl, repository, icons } = card;
  return document(
    {
      name,
      version,
      description,
      title,
      websiteUrl: websiteUrl?.href,
      repository,
      icons,
      remotes: [{ type: "streamable-http", url, supportedProtocolVersions: protocolVersions }],
    },
    "application/json",
  );
}

/**
 * The handler of `/.well-known/ai-catalog.json`.
 *
 * @example
 * ```ts
 * const handle = aiCatalog([new URL("https://mcp.example.com/mcp/server-card")]);
 * ```
 */
export function aiCatalog(cards: readonly URL[]): (request: Request) => Promise<Response> {
  const entries = cards.map(({ href }) => ({
    identifier: href,
    mediaType: "application/mcp-server-card+json",
    url: href,
  }));
  return document({ specVersion: "1.0", entries }, "application/ai-catalog+json");
}
