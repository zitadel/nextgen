import { builders } from "magicast";

import { configCandidates } from "./config-paths";
import type { FileOp, WiringVerdict } from "./file-writer/types";
import { PROXY_PATH } from "./proxy";
import { ConfigModule } from "./utils/config-module";
import { withLfLineEnds } from "./utils/line-ends";

const VITE_CONFIG_LABEL = "the Vite config (vite.config.*)";
const VITE_CONFIG_PATHS = configCandidates("vite.config");

/** The candidate paths of the Vite config the `/__nextgen` wiring is merged into. */
export function viteConfigPaths(): ReadonlyArray<string> {
  return VITE_CONFIG_PATHS;
}

/** The marker the managed `/__nextgen` entry carries. An entry without one is the developer's. */
const PROXY_MARKER = "zitadel:proxy:v5";
const ANY_MANAGED_MARKER = /zitadel:proxy:v\d/;

/**
 * The text an unmarked `/__nextgen` entry from the oldest CLI holds: its bearer hook reads the
 * project secret. Every fingerprint must be present for the entry to count as that CLI's.
 */
const LEGACY_FINGERPRINTS = [
  'loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_PROJECT_SECRET',
  "const bearer = `Bearer ${secret}`;",
];

/** The address the generated proxy forwards to: `ZITADEL_URL`, else the address setup wrote. */
function serverAddress(fallback: string): string {
  return `((url) => {
  if (!URL.canParse(url) || !["http:", "https:"].includes(new URL(url).protocol)) {
    throw new Error(\`ZITADEL_URL is not an http(s) URL: \${url}\`);
  }
  return new URL(url).origin;
})(loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_URL || ${JSON.stringify(fallback)})`;
}

/** The OAuth metadata path under the proxy prefix: RFC 8414 puts the well-known segment before the issuer's path. */
const OAUTH_METADATA_KEY = `/.well-known/oauth-authorization-server${PROXY_PATH}`;

/** The `server.proxy` keys the managed wiring writes. */
const MANAGED_KEYS: ReadonlyArray<string> = [PROXY_PATH, OAUTH_METADATA_KEY];

/**
 * The text of a managed entry: a plain rewrite that forwards the request and names the prefix in
 * `X-Forwarded-Prefix`, so the server builds its issuer under the prefix. It adds no credential.
 * The browser sends the publishable key itself.
 */
function proxyEntryCode(server: string, rewrite: string): string {
  return `/* ${PROXY_MARKER} */ {
  target: ${serverAddress(server)},
  changeOrigin: true,
  xfwd: true,
  headers: { "X-Forwarded-Prefix": "${PROXY_PATH}" },
  rewrite: (path) => ${rewrite},
}`;
}

/** The text of the managed entry for `key`: the app's requests lose the prefix, and the metadata path loses it from the middle. */
function entryCodeOf(key: string, server: string): string {
  if (key === PROXY_PATH) {
    return proxyEntryCode(server, `path.replace(/^\\${PROXY_PATH}/, "").replace(/^(?!\\/)/, "/")`);
  }
  return proxyEntryCode(server, `path.replace("${PROXY_PATH}", "")`);
}

/** The slice of a babel AST node this module reads. */
interface AstNode {
  readonly type: string;
  readonly start: number;
  readonly end: number;
  readonly key?: { readonly name?: string; readonly value?: unknown };
  readonly value?: AstNode;
  readonly properties?: ReadonlyArray<AstNode>;
}

function rootOf(text: string): AstNode | undefined {
  const config = ConfigModule.open(text, VITE_CONFIG_LABEL, { tabWidth: 1 }).exportedObject();
  return (config as { $ast?: AstNode }).$ast;
}

function propertyOf(node: AstNode | undefined, name: string): AstNode | undefined {
  return node?.properties?.find((property) => {
    return (
      (property.type === "ObjectProperty" || property.type === "ObjectMethod") &&
      (property.key?.name === name || property.key?.value === name)
    );
  });
}

/**
 * Removes `node` and the separator after it: the comma, with any whitespace or line breaks
 * between the entry and the comma, so the object still parses. A line the entry starts is removed whole.
 */
function cutProperty(text: string, node: AstNode): string {
  const lineStart = text.lastIndexOf("\n", node.start - 1) + 1;
  const start = /^[\t ]*$/.test(text.slice(lineStart, node.start)) ? lineStart : node.start;
  const after = text.slice(node.end);
  const comma = commaIndexAfter(after);
  if (comma !== -1) {
    // Only the comma goes; the whitespace and comments before it stay, so no comment is lost.
    const kept = after.slice(0, comma);
    return text.slice(0, start) + kept + text.slice(node.end + comma + 1);
  }
  const separator =
    after.match(/^\s*,[\t ]*\r?\n?/)?.[0] ?? after.match(/^[\t ]*\r?\n?/)?.[0] ?? "";
  return text.slice(0, start) + text.slice(node.end + separator.length);
}

/**
 * The index of the comma that separates the entry from the next property, when only whitespace
 * and comments come before it; -1 otherwise. A plain scan, so a long run of comments cannot backtrack.
 */
function commaIndexAfter(text: string): number {
  let i = 0;
  while (i < text.length) {
    if (/\s/.test(text.charAt(i))) {
      i++;
    } else if (text.startsWith("/*", i)) {
      const close = text.indexOf("*/", i + 2);
      if (close === -1) {
        return -1;
      }
      i = close + 2;
    } else if (text.startsWith("//", i)) {
      const eol = text.indexOf("\n", i);
      if (eol === -1) {
        return -1;
      }
      i = eol + 1;
    } else {
      return text.charAt(i) === "," ? i : -1;
    }
  }
  return -1;
}

/**
 * `out`, the transform's result for `source`, with its `/__nextgen` entry as `source` holds it: an
 * entry an earlier CLI or the developer wrote stays, and a config that had none gets none. A new
 * entry would drop the sign-in's credential before the client sends the publishable key.
 */
export function keepLegacyEntry(source: string, out: string): string {
  return MANAGED_KEYS.reduce((kept, key) => keepLegacyEntryUnder(source, kept, key), out);
}

function keepLegacyEntryUnder(source: string, out: string, key: string): string {
  const written = managedEntryOf(out, key);
  if (written === undefined) {
    return out;
  }
  const existing = managedEntryOf(source, key);
  if (existing === undefined) {
    return cutProperty(out, written);
  }
  return (
    out.slice(0, written.start) +
    source.slice(existing.start, existing.end) +
    out.slice(written.end)
  );
}

/** Whether `text`, a `/__nextgen` entry's own text, is the oldest CLI's, whose bearer hook reads the secret. */
function isLegacyManagedProxy(text: string): boolean {
  return LEGACY_FINGERPRINTS.every((fingerprint) => {
    return text.includes(fingerprint);
  });
}

/** The entry under `key` in the `server.proxy` object of `text`, or undefined when there is none. Throws when `text` cannot be read. */
function managedEntryOf(text: string, key: string = PROXY_PATH): AstNode | undefined {
  const proxy = propertyOf(propertyOf(rootOf(text), "server")?.value, "proxy")?.value;
  return propertyOf(proxy, key);
}

/**
 * `text` without the `/__nextgen` entry an earlier CLI wrote, marked or the oldest unmarked
 * shape. The entry's own text decides, so an unrelated proxy's hook never claims it. A
 * `/__nextgen` entry that reads the project secret and is the developer's own throws,
 * since nothing here may rewrite it.
 */
function withoutManagedEntry(text: string): string {
  return MANAGED_KEYS.reduce((kept, key) => withoutEntry(kept, key), text);
}

function withoutEntry(text: string, key: string): string {
  const entry = managedEntryOf(text, key);
  if (entry === undefined) {
    return text;
  }
  const printed = text.slice(entry.start, entry.end);
  if (ANY_MANAGED_MARKER.test(printed) || isLegacyManagedProxy(printed)) {
    return cutProperty(text, entry);
  }
  if (printed.includes("ZITADEL_PROJECT_SECRET")) {
    throw new Error(
      "The Vite config has its own /__nextgen proxy that reads ZITADEL_PROJECT_SECRET; remove it, since zitadel setup now provides the proxy.",
    );
  }
  return text;
}

/**
 * Builds the transform that writes the `/__nextgen` rewrite into the project's Vite config.
 * It replaces an entry an earlier CLI wrote, leaves the developer's own entries alone, sets
 * `server.port` and `strictPort` when they are unset, and moves a port still on `previousPort`.
 * Throws `E_VALIDATION` when the file is absent (ConfigModule).
 */
export function viteProxyEdit(
  devPort: number,
  server: string,
  previousPort?: number,
): (source: string | undefined) => string {
  return (source) => {
    const file = ConfigModule.open(source, VITE_CONFIG_LABEL);
    return withLfLineEnds(file.source, (text) => {
      const cleaned = withoutManagedEntry(text);
      const config = ConfigModule.open(cleaned, VITE_CONFIG_LABEL);
      const exported = config.exportedObject();
      exported.server ??= {};
      const serverConfig = config.objectAt(exported, "server");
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
      serverConfig.proxy ??= {};
      const proxyConfig = config.objectAt(serverConfig, "proxy");
      const addsProxy = MANAGED_KEYS.some((key) => proxyConfig[key] === undefined);
      for (const key of MANAGED_KEYS) {
        if (proxyConfig[key] === undefined) {
          proxyConfig[key] = builders.raw(entryCodeOf(key, server));
        }
      }
      const addsImport = !config.module.imports.$items.some((item) => {
        return item.local === "loadEnv" && item.from === "vite";
      });
      if (addsImport) {
        config.module.imports.$append({ from: "vite", imported: "loadEnv", local: "loadEnv" });
      }
      const changed = cleaned !== text || movesPort || pinsStrictPort || addsProxy || addsImport;
      return changed ? config.render(true) : text;
    });
  };
}

/**
 * The doctor's verdict on the `/__nextgen` entry: `applied` when it is the entry this CLI
 * writes, `outdated` when an earlier CLI wrote it (doctor --fix replaces it), and `detached`
 * when there is none. An entry the developer wrote is `unknown`, since it is not ours to judge.
 */
export function viteProxyVerdict(source: string): WiringVerdict {
  let entry: AstNode | undefined;
  try {
    entry = managedEntryOf(source);
  } catch {
    return { unknown: "the Vite config cannot be read to find its /__nextgen proxy" };
  }
  if (entry === undefined) {
    return source.includes(PROXY_PATH)
      ? { unknown: "its /__nextgen proxy is not the one zitadel setup writes" }
      : "detached";
  }
  const printed = source.slice(entry.start, entry.end);
  if (printed.includes(`/* ${PROXY_MARKER} */`)) {
    return wiringComplete(source) ? "applied" : "detached";
  }
  if (ANY_MANAGED_MARKER.test(printed) || isLegacyManagedProxy(printed)) {
    return {
      outdated: "the /__nextgen proxy was written by an older CLI; doctor --fix replaces it",
    };
  }
  return { unknown: "its /__nextgen proxy is not the one zitadel setup writes" };
}

/**
 * Whether `source` holds the rest of the wiring the transform writes: the `loadEnv` import from
 * `vite`, and the server's `port` and `strictPort`. Their values are the developer's to choose.
 */
function wiringComplete(source: string): boolean {
  const importsLoadEnv = ConfigModule.open(source, VITE_CONFIG_LABEL).module.imports.$items.some(
    (item) => {
      return item.local === "loadEnv" && item.from === "vite";
    },
  );
  const server = propertyOf(rootOf(source), "server")?.value;
  const proxy = propertyOf(server, "proxy")?.value;
  return (
    importsLoadEnv &&
    propertyOf(server, "port") !== undefined &&
    propertyOf(server, "strictPort") !== undefined &&
    MANAGED_KEYS.every((key) => propertyOf(proxy, key) !== undefined)
  );
}

/** The file-op that writes the proxy into the Vite config, infrastructure the doctor checks. */
export function buildViteProxyOp(devPort: number, server: string, previousPort?: number): FileOp {
  return {
    kind: "edit",
    path: [...VITE_CONFIG_PATHS],
    edit: viteProxyEdit(devPort, server, previousPort),
    wiring: "infrastructure",
    verify: viteProxyVerdict,
  };
}

/** Capability the Vite-based patchers share: the config wiring. */
export interface ViteSupport {
  viteProxyOp(devPort: number, server: string, previousPort?: number): FileOp;
}
