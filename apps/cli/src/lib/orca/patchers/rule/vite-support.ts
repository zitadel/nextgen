import { builders } from "magicast";

import { ManagedFile } from "@/lib/orca/managed-file";
import { configCandidates } from "./config-paths";
import type { FileOp } from "./file-writer/types";
import {
  AUTHORIZATION_SERVER_METADATA_PATH,
  METADATA_PROXY_PATH,
  PROXY_OAUTH_MARKER,
  refusalStatements,
  refusedResponseStatements,
} from "./oauth-route";
import { PROXY_PATH } from "./proxy";
import {
  assertNoUnreviewedProjectSecretProxy,
  EXCHANGE_PATH_CHECK,
  hasProxyCredentialPolicyMarker,
} from "./proxy-credential-policy";
import { indented, viteSessionCookieStatements } from "./session-cookie";
import { ConfigModule } from "./utils/config-module";

/**
 * The file the Vite config loads its dev proxy from. The CLI writes it whole and
 * owns it: an upgrade rewrites it, so the proxy never has to be found and edited
 * inside the customer's config.
 */
export const VITE_PROXY_FILE = "zitadel-proxy.mjs";

/** The export of {@link VITE_PROXY_FILE} the config spreads into `server.proxy`. */
const VITE_PROXY_EXPORT = "zitadelProxy";

/** The call the config makes to get the proxy entries. */
const VITE_PROXY_CALL = `${VITE_PROXY_EXPORT}()`;

/** The config's label in the errors and the verdicts of the Vite patchers. */
const VITE_CONFIG_LABEL = "the Vite config (vite.config.*)";

/**
 * The generated `target`: `ZITADEL_URL` as Vite loads it, or `fallback`, the
 * address setup wrote. An empty value counts as none, so an empty `ZITADEL_URL`
 * in the process environment lands on the fallback. The address is reduced to its
 * origin, because the proxy forwards under a path. One that is no http(s) URL
 * fails, naming the variable, rather than starting a proxy that answers 502.
 *
 * @param fallback - The address setup ran against.
 * @returns The expression that evaluates to the origin.
 */
function serverAddress(fallback: string): string {
  return `((url) => {
  if (!URL.canParse(url) || !["http:", "https:"].includes(new URL(url).protocol)) {
    throw new Error(\`ZITADEL_URL is not an http(s) URL: \${url}\`);
  }
  return new URL(url).origin;
})(loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_URL || ${JSON.stringify(fallback)})`;
}

/**
 * `code` with every line but its first indented by `indent`.
 *
 * @param code - The text to indent.
 * @param indent - The indentation to add after each line break.
 * @returns The indented text.
 */
function indentedTail(code: string, indent: string): string {
  return code.replace(/\n/g, `\n${indent}`);
}

/**
 * The listener that attaches the project secret to the session exchange only.
 *
 * @param indent - The indentation of the listener.
 * @returns The generated listener.
 */
function bearerListener(indent: string): string {
  return `${indent}proxy.on("proxyReq", (proxyReq) => {
${indent}  const pathname = new URL(proxyReq.path, "http://zitadel.local").pathname;
${indent}  if (
${indent}    proxyReq.method === "POST" &&
${indent}    ${EXCHANGE_PATH_CHECK} &&
${indent}    !proxyReq.getHeader("authorization")
${indent}  ) {
${indent}    proxyReq.setHeader("authorization", bearer);
${indent}  }
${indent}});`;
}

/**
 * The listener that sets the forwarded headers the server reads on every request
 * the proxy sends: the proxy path, which the server builds the issuer from, and
 * the login page, which the authorization endpoint redirects to. An SPA has no
 * configured login page, so the server's default `/login` is sent. Each header
 * replaces any value the browser sent.
 *
 * @param indent - The indentation of the listener.
 * @returns The generated listener.
 */
function forwardingHeadersListener(indent: string): string {
  return `${indent}proxy.on("proxyReq", (proxyReq) => {
${indent}  proxyReq.setHeader("x-forwarded-prefix", "${PROXY_PATH}");
${indent}  proxyReq.setHeader("x-zitadel-login-path", "/login");
${indent}});`;
}

/**
 * The `/__nextgen` entry of the generated proxy file: the app's same-origin
 * routes to the backend, the secret on the session exchange only, the forwarded
 * headers and the session-cookie hooks.
 *
 * @param server - The address setup ran against, the fallback for `ZITADEL_URL`.
 * @returns The entry as an object literal.
 */
function proxyEntryCode(server: string): string {
  return `{
    target: ${indentedTail(serverAddress(server), "    ")},
    changeOrigin: true,
    xfwd: true,
    rewrite: (path) => path.replace(/^\\${PROXY_PATH}/, "").replace(/^(?!\\/)/, "/"),
    bypass: (req, res) => {
      const projectId = loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_PROJECT_ID;
      ${refusalStatements("      ")}
      if (!refused) {
        return undefined;
      }
      ${refusedResponseStatements("      ")}
    },
    configure: (proxy) => {
      const secret = loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_PROJECT_SECRET;
      if (!secret) {
        throw new Error("ZITADEL_PROJECT_SECRET is not set; add it to .env.local (zitadel setup writes it).");
      }
      const bearer = \`Bearer \${secret}\`;
${bearerListener("      ")}
${forwardingHeadersListener("      ")}
${indented(viteSessionCookieStatements(), "      ")}
    },
  }`;
}

/**
 * The entry of the RFC 8414 metadata of the app's own issuer. A client reads it
 * at `/.well-known/oauth-authorization-server/__nextgen/oauth/{project}`, and the
 * entry forwards it to `/.well-known/oauth-authorization-server/oauth/{project}`
 * of the server. It carries the same headers and refusal as the `/__nextgen`
 * entry, and no project secret: the metadata is public.
 *
 * @param server - The address setup ran against, the fallback for `ZITADEL_URL`.
 * @returns The entry as an object literal.
 */
function metadataEntryCode(server: string): string {
  return `{
    target: ${indentedTail(serverAddress(server), "    ")},
    changeOrigin: true,
    xfwd: true,
    rewrite: (path) => path.replace("${METADATA_PROXY_PATH}", "${AUTHORIZATION_SERVER_METADATA_PATH}"),
    bypass: (req, res) => {
      const projectId = loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_PROJECT_ID;
      ${refusalStatements("      ")}
      if (!refused) {
        return undefined;
      }
      ${refusedResponseStatements("      ")}
    },
    configure: (proxy) => {
${forwardingHeadersListener("      ")}
    },
  }`;
}

/**
 * The contents of {@link VITE_PROXY_FILE}: an ES module that exports the proxy
 * entries of the app, keyed by path, for `server.proxy`. The CLI writes it whole.
 *
 * @param server - The address setup ran against, the fallback for `ZITADEL_URL`.
 * @returns The file's text.
 */
export function viteProxyFileContents(server: string): string {
  return `${ManagedFile.MARKER}
/* ${PROXY_OAUTH_MARKER} */
import { loadEnv } from "vite";

/**
 * The same-origin dev proxy of the app's \`/__nextgen\` routes, for \`server.proxy\`.
 * It forwards the browser's calls to the Zitadel backend, attaches the project
 * secret to the session exchange only, and routes the app's own OAuth issuer.
 *
 * @returns The proxy entries, keyed by path.
 */
export function ${VITE_PROXY_EXPORT}() {
  return {
    "${PROXY_PATH}": ${proxyEntryCode(server)},
    "${METADATA_PROXY_PATH}": ${metadataEntryCode(server)},
  };
}
`;
}

/** The imports the config gets for the proxy file. */
const VITE_PROXY_IMPORT = {
  from: `./${VITE_PROXY_FILE}`,
  imported: VITE_PROXY_EXPORT,
  local: VITE_PROXY_EXPORT,
} as const;

/** The slice of a babel AST node the config edits walk. */
interface AstNode {
  readonly type: string;
  readonly start: number;
  readonly end: number;
  /** An object property's key: an identifier's `name`, a string literal's `value`. */
  readonly key?: { readonly name?: string; readonly value?: unknown };
  readonly value?: AstNode;
  readonly properties?: ReadonlyArray<AstNode>;
}

/**
 * The property `name` of an object literal node, if it has one.
 *
 * @param node - The object literal node.
 * @param name - The key to find.
 * @returns The property node, or `undefined`.
 */
function propertyOf(node: AstNode | undefined, name: string): AstNode | undefined {
  return node?.properties?.find((property) => {
    return (
      (property.type === "ObjectProperty" || property.type === "ObjectMethod") &&
      (property.key?.name === name || property.key?.value === name)
    );
  });
}

/**
 * The root object of the config's syntax tree, read with offsets that index the
 * source itself, so a node's `start` and `end` slice the text.
 *
 * @param text - The config's text.
 * @returns The root node.
 */
function rootOf(text: string): AstNode | undefined {
  // At tabWidth 1 the node offsets index the source itself; at recast's default a tab counts
  // as four, which a tab-indented config would expose.
  const config = ConfigModule.open(text, VITE_CONFIG_LABEL, { tabWidth: 1 }).exportedObject();
  return (config as { $ast?: AstNode }).$ast;
}

/**
 * The `server.proxy` value of a config's text, as its node.
 *
 * @param text - The config's text.
 * @returns The value node, or `undefined` when the config has no `server.proxy`.
 */
function proxyValueOf(text: string): AstNode | undefined {
  return propertyOf(propertyOf(rootOf(text), "server")?.value, "proxy")?.value;
}

/**
 * The `/__nextgen` or metadata entry the CLI wrote into the config before the
 * proxy moved to its own file. Those entries carry the credential-policy marker.
 *
 * @param text - The config's text.
 * @param key - The proxy key to find.
 * @returns The entry's property node, or `undefined`.
 */
function managedEntryOf(text: string, key: string): AstNode | undefined {
  const entry = propertyOf(proxyValueOf(text), key);
  return entry && hasProxyCredentialPolicyMarker(text.slice(entry.start, entry.end))
    ? entry
    : undefined;
}

/**
 * Removes the property at `node` from `text`, with its trailing comma, its
 * indentation and its line break.
 *
 * @param text - The config's text.
 * @param node - The property to remove.
 * @returns The text without it.
 */
function cutProperty(text: string, node: AstNode): string {
  let start = node.start;
  let end = node.end;
  if (text[end] === ",") {
    end += 1;
  }
  const lineStart = text.lastIndexOf("\n", start - 1) + 1;
  if (/^[\t ]*$/.test(text.slice(lineStart, start))) {
    start = lineStart;
  }
  if (text[end] === "\r") {
    end += 1;
  }
  if (text[end] === "\n") {
    end += 1;
  }
  return text.slice(0, start) + text.slice(end);
}

/**
 * The CLI's own `/__nextgen` entries, both of the two the config carried before
 * the proxy file, removed from `text`. The `/__nextgen` entry of the CLI before
 * the credential-policy marker is removed too, since its bearer hook is the one
 * this file replaces. A hand-written entry is left as it is.
 *
 * @param text - The config's text, LF or CRLF.
 * @returns The text without the CLI's entries.
 */
function withoutManagedEntries(text: string): string {
  const legacy = isLegacyManagedProxy(text);
  let working = text;
  for (const key of [PROXY_PATH, METADATA_PROXY_PATH]) {
    const entry = managedEntryOf(working, key);
    if (entry) {
      working = cutProperty(working, entry);
    } else if (key === PROXY_PATH && legacy) {
      const unmarked = propertyOf(proxyValueOf(working), key);
      if (unmarked) {
        working = cutProperty(working, unmarked);
      }
    }
  }
  return working;
}

/** The bearer listener an unmarked CLI proxy from before the credential-policy marker carries. */
const LEGACY_PROXY_REQUEST_LISTENER =
  /(^[\t ]*)proxy\.on\("proxyReq", \(proxyReq\) => \{\r?\n\1 {2}proxyReq\.setHeader\("authorization", bearer\);\r?\n\1\}\);/m;

/**
 * Whether `text` holds the exact proxy the CLI wrote before the credential-policy
 * marker, with its unconditional bearer listener. Only that shape counts: a
 * hand-written proxy that happens to mention the secret does not.
 *
 * @param text - The config's text.
 * @returns `true` for that shape.
 */
function isLegacyManagedProxy(text: string): boolean {
  if (hasProxyCredentialPolicyMarker(text)) {
    return false;
  }
  return (
    [
      'loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_PROJECT_SECRET',
      'throw new Error("ZITADEL_PROJECT_SECRET is not set; add it to .env.local (zitadel setup writes it).")',
      "const bearer = `Bearer ${secret}`;",
    ].every((fingerprint) => {
      return text.includes(fingerprint);
    }) && LEGACY_PROXY_REQUEST_LISTENER.test(text)
  );
}

/**
 * Makes `server.proxy` spread the proxy file's entries. An absent proxy is left
 * for magicast to set, and an empty one becomes the call alone; any other proxy
 * keeps its own entries, which win over the file's, as the author chose.
 *
 * @param text - The config's text after magicast wrote it.
 * @returns The text with the proxy attached.
 */
function attachedProxy(text: string): string {
  const value = proxyValueOf(text);
  if (!value) {
    return text;
  }
  const printed = text.slice(value.start, value.end);
  if (printed === VITE_PROXY_CALL || printed.includes(`...${VITE_PROXY_CALL}`)) {
    return text;
  }
  const replacement = /^\{\s*\}$/.test(printed)
    ? VITE_PROXY_CALL
    : `{ ...${VITE_PROXY_CALL}, ...${printed} }`;
  return text.slice(0, value.start) + replacement + text.slice(value.end);
}

/**
 * Builds the pure `edit` transform the file-writer applies to the project's Vite
 * config (`vite.config.*`). It imports the proxy file's entries and spreads them
 * into `server.proxy`, sets `server.port` and `strictPort` when they are unset,
 * and removes the CLI's own proxy entries that an earlier setup wrote into the
 * config. Everything else in the config keeps its formatting. Returns the source
 * untouched when nothing needs to change.
 *
 * `previousPort` moves the app: a `server.port` still on that port is rewritten to
 * `devPort`, while any other pinned port stays the user's. Throws `E_VALIDATION`
 * when the file is absent or the config object cannot be reached.
 *
 * @param devPort - The port the app's dev server listens on.
 * @param previousPort - The port the app ran on before, if it is moving.
 * @returns The transform.
 */
export function viteProxyEdit(
  devPort: number,
  previousPort?: number,
): (source: string | undefined) => string {
  return (source) => {
    const cleaned = source === undefined ? undefined : withoutManagedEntries(source);
    if (cleaned !== undefined) {
      assertNoUnreviewedProjectSecretProxy(cleaned, VITE_CONFIG_LABEL);
    }
    const file = ConfigModule.open(cleaned, VITE_CONFIG_LABEL);
    const config = file.exportedObject();
    config.server ??= {};
    const serverConfig = file.objectAt(config, "server");
    const movesPort =
      serverConfig.port === undefined ||
      (previousPort !== undefined &&
        serverConfig.port === previousPort &&
        devPort !== previousPort);
    if (movesPort) {
      serverConfig.port = devPort;
    }
    const pinsStrictPort = serverConfig.strictPort === undefined;
    if (pinsStrictPort) {
      serverConfig.strictPort = true;
    }
    const addsProxy = serverConfig.proxy === undefined;
    serverConfig.proxy ??= builders.raw(VITE_PROXY_CALL);
    const missingImport = !file.module.imports.$items.some((item) => {
      return item.local === VITE_PROXY_IMPORT.local && item.from === VITE_PROXY_IMPORT.from;
    });
    if (missingImport) {
      file.module.imports.$add({ ...VITE_PROXY_IMPORT });
    }
    const changed =
      cleaned !== source ||
      movesPort ||
      pinsStrictPort ||
      addsProxy ||
      missingImport ||
      (cleaned !== undefined && attachedProxy(cleaned) !== cleaned);
    // Nothing was missing: return the source untouched, so the file-writer skips it and
    // magicast does not reformat an already-patched config.
    return attachedProxy(file.render(changed));
  };
}

/**
 * The file-op that writes {@link VITE_PROXY_FILE}. The CLI owns the file, so every
 * setup and upgrade rewrites it whole.
 *
 * @param server - The address setup ran against, the fallback for `ZITADEL_URL`.
 * @returns The file-op.
 */
/** The declaration file that types {@link VITE_PROXY_FILE} for a TypeScript config. */
export const VITE_PROXY_TYPES_FILE = "zitadel-proxy.d.mts";

/**
 * The declaration of {@link VITE_PROXY_FILE}, so a TypeScript config that imports
 * the proxy file type-checks under strict settings.
 *
 * @returns The declaration file's text.
 */
function viteProxyTypesContents(): string {
  return `${ManagedFile.MARKER}
import type { ProxyOptions } from "vite";

/** The dev proxy entries of the app, keyed by path, for \`server.proxy\`. */
export declare function ${VITE_PROXY_EXPORT}(): Record<string, ProxyOptions>;
`;
}

/**
 * The file-ops that write the proxy file and its declaration. The CLI owns both,
 * so every setup and upgrade rewrites them whole.
 *
 * @param server - The address setup ran against, the fallback for `ZITADEL_URL`.
 * @returns The file-ops, in the order they are written.
 */
export function buildViteProxyFileOps(server: string): ReadonlyArray<FileOp> {
  return [
    { kind: "write", path: VITE_PROXY_FILE, contents: viteProxyFileContents(server) },
    { kind: "write", path: VITE_PROXY_TYPES_FILE, contents: viteProxyTypesContents() },
  ];
}

/** Candidate Vite config filenames, in resolution priority. */
const VITE_CONFIG_PATHS = configCandidates("vite.config");

/**
 * Capability shared by every Vite-based patcher (React, Vue, Solid, Svelte, Qwik):
 * the two file-ops that make the dev proxy the app's. A patcher declares
 * `implements ViteSupport` and spreads {@link ViteSupport.viteProxyOp} and
 * {@link ViteSupport.viteProxyFileOp} into its ops.
 */
export interface ViteSupport {
  /** The `edit` file-op that imports the proxy file into the Vite config and spreads it. */
  viteProxyOp(devPort: number, previousPort?: number): FileOp;
  /** The `write` file-ops that write the proxy file the config imports, and its declaration. */
  viteProxyFileOps(server: string): ReadonlyArray<FileOp>;
}

/**
 * Builds the shared Vite-config proxy {@link FileOp} for a {@link ViteSupport}
 * patcher.
 *
 * @param devPort - The port the app's dev server listens on.
 * @param previousPort - The port the app ran on before, if it is moving.
 * @returns The file-op.
 */
export function buildViteProxyOp(devPort: number, previousPort?: number): FileOp {
  return {
    kind: "edit",
    path: [...VITE_CONFIG_PATHS],
    edit: viteProxyEdit(devPort, previousPort),
    // The dev proxy is the auth request path, so the doctor's managed-files check fails
    // when the config no longer imports and spreads it.
    wiring: "infrastructure",
  };
}
