/**
 * The MCP client configuration written beside the app (ADR 092, open
 * question 1) by `project create`: a root `.mcp.json`, the file Claude Code and the Copilot agent
 * in VS Code read, naming the project's MCP endpoint, so that a coding agent
 * started in the project is connected to the project with no step of its own.
 *
 * The file is committed, so it holds no secret. Claude Code takes the bearer
 * from `headersHelper`, a command it runs in the project's directory once the
 * person trusted the folder, which reads the project secret from the
 * git-ignored `.zitadel/secret`. VS Code runs no helper: it sends `headers`,
 * whose `${ZITADEL_PROJECT_SECRET:-}` it fills from the environment it was
 * started in. Where both apply, the helper's header replaces the static one.
 *
 * A configuration someone wrote stays as it is: `project create` adds its server to a
 * file that names no server of that name, and leaves alone a file it cannot
 * read as JSON, which it warns about.
 */
import { apiBaseUrl } from "@/lib/backend/transport";
import { isObject, parseJsonOrUndefined, setJsonValue } from "@/lib/json";
import { cellOfProject } from "./cell";

/** The file `project create` writes, at the project's root. */
export const MCP_CONFIG_FILE = ".mcp.json";

/** The name the endpoint is configured under: a client's tools are `mcp__zitadel__…`. */
const MCP_SERVER_NAME = "zitadel";

/**
 * The command Claude Code runs for the endpoint's headers: it prints the
 * project secret of `.zitadel/secret` as a bearer, as the JSON object of
 * headers Claude Code reads from it. Node is there in every app `project create`
 * supports, and it runs in the directory `.mcp.json` is in.
 */
export const MCP_HEADERS_HELPER =
  "node -p \"JSON.stringify({Authorization:'Bearer '+JSON.parse(require('fs').readFileSync('.zitadel/secret','utf8')).project_secret})\"";

/**
 * The header a client that runs no helper sends: the project secret, from the
 * environment it was started in. The CLI and the app read the same variable.
 * Its empty default keeps Claude Code, whose helper's header replaces this
 * one, from warning about a variable it does not need.
 */
const STATIC_AUTHORIZATION = "Bearer ${ZITADEL_PROJECT_SECRET:-}";

/** The server entry `project create` writes, in the order a person reads it. */
type McpServerEntry = Readonly<{
  type: "http";
  url: string;
  headers: Readonly<{ Authorization: string }>;
  headersHelper: string;
}>;

/**
 * The MCP endpoint that takes a project's secret.
 *
 * @remarks
 * A project in a cell has an endpoint of its own, which the cell serves (ADR
 * 103 §12). The server's shared endpoint is the platform's there, which holds
 * no key of another cell's project and refuses its secret with a `401`. The
 * create says which it is: a deployment with cells creates a project only in
 * the residency a create names, and a server without cells refuses one. The
 * id does not say it, since a server without cells mints ids of whatever cell
 * it is configured with.
 *
 * A server without cells keeps the shared endpoint: it takes every project's
 * secret, and has the tools for a project's members, roles and invitations,
 * which a project's own endpoint leaves out.
 *
 * @param server - The server `project create` created the project on.
 * @param projectId - The project's id.
 * @param residency - The residency the project was created in, or `undefined`
 *   for a create that named none.
 * @returns The endpoint's URL, or `undefined` for a server that is not
 * one (`mock`), which has no endpoint to connect to.
 */
export function mcpEndpointOf(
  server: string,
  projectId: string,
  residency: string | undefined,
): string | undefined {
  if (!URL.canParse(server)) {
    return undefined;
  }
  const { protocol } = new URL(server);
  if (protocol !== "http:" && protocol !== "https:") {
    return undefined;
  }
  const base = apiBaseUrl(server);
  return residency === undefined || cellOfProject(projectId) !== residency
    ? `${base}/mcp`
    : `${base}/projects/${encodeURIComponent(projectId)}/mcp`;
}

/**
 * @param url - The endpoint's URL.
 * @returns The entry that connects a client to it.
 */
export function mcpServerEntry(url: string): McpServerEntry {
  return {
    type: "http",
    url,
    headers: { Authorization: STATIC_AUTHORIZATION },
    headersHelper: MCP_HEADERS_HELPER,
  };
}

/**
 * Adds the endpoint to an MCP client's configuration, leaving everything the
 * file already says as it is.
 *
 * @remarks
 * Only a missing entry is added: a file that already names a server
 * `zitadel`, whatever it says, was written by someone, perhaps `project create` on an
 * earlier run, and is theirs. A file that is no JSON object, or whose
 * `mcpServers` is no object, is left as it is too: `project create` does not rewrite what
 * it cannot read. Pure and idempotent, so the file-writer writes nothing when
 * the answer is the source.
 *
 * @param source - The file's text, or `undefined` when there is none.
 * @param url - The endpoint's URL.
 * @returns The file's text with the endpoint configured.
 */
export function upsertMcpServer(source: string | undefined, url: string): string {
  const entry = mcpServerEntry(url);
  if (isBlank(source)) {
    return `${JSON.stringify({ mcpServers: { [MCP_SERVER_NAME]: entry } }, null, 2)}\n`;
  }
  const servers = mcpServersOf(source);
  if (servers === undefined || MCP_SERVER_NAME in servers) {
    return source;
  }
  return setJsonValue(source, MCP_CONFIG_FILE, ["mcpServers", MCP_SERVER_NAME], entry);
}

/**
 * The URL a client's configuration already names for the endpoint's server
 * name, which {@link upsertMcpServer} leaves as it is.
 *
 * @param source - The file's text, or `undefined` when there is none.
 * @returns The `url` of its `zitadel` server, or `undefined` when it names
 *   none, names one without a URL, or cannot be read as JSON.
 */
export function configuredMcpUrl(source: string | undefined): string | undefined {
  const entry = isBlank(source) ? undefined : mcpServersOf(source)?.[MCP_SERVER_NAME];
  return isObject(entry) && typeof entry.url === "string" ? entry.url : undefined;
}

/**
 * Whether a client's configuration is one {@link upsertMcpServer} can add a
 * server to: absent, empty, or a JSON object whose `mcpServers`, when it has
 * them, are an object.
 *
 * @param source - The file's text, or `undefined` when there is none.
 * @returns Whether it can be read.
 */
export function isMcpConfig(source: string | undefined): boolean {
  return isBlank(source) || mcpServersOf(source) !== undefined;
}

/**
 * @param source - The file's text, or `undefined` when there is none.
 * @returns Whether there is nothing in it.
 */
function isBlank(source: string | undefined): source is undefined | "" {
  return source === undefined || source.trim() === "";
}

/**
 * The servers a client's configuration names.
 *
 * @param source - The file's text.
 * @returns Its `mcpServers`, empty when it has none, or `undefined` when the
 *   file cannot be read as a JSON object of servers.
 */
function mcpServersOf(source: string): Record<string, unknown> | undefined {
  const parsed = parseJsonOrUndefined(source);
  if (!isObject(parsed)) {
    return undefined;
  }
  const { mcpServers = {} } = parsed;
  return isObject(mcpServers) ? mcpServers : undefined;
}
