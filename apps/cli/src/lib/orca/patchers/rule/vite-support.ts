import { builders } from "magicast";

import { configCandidates } from "./config-paths";
import type { FileOp, WiringVerdict } from "./file-writer/types";
import { PROXY_PATH } from "./proxy";
import { ConfigModule } from "./utils/config-module";
import { withLfLineEnds } from "./utils/line-ends";

const VITE_CONFIG_LABEL = "the Vite config (vite.config.*)";
const VITE_CONFIG_PATHS = configCandidates("vite.config");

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

/**
 * The generated `/__nextgen` entry: a plain rewrite that strips the prefix and forwards the
 * request. It adds no header and no credential. The browser sends the publishable key itself.
 */
function proxyEntryCode(server: string): string {
  return `/* ${PROXY_MARKER} */ {
  target: ${serverAddress(server)},
  changeOrigin: true,
  xfwd: true,
  rewrite: (path) => path.replace(/^\\${PROXY_PATH}/, "").replace(/^(?!\\/)/, "/"),
}`;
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

function cutProperty(text: string, node: AstNode): string {
  const lineStart = text.lastIndexOf("\n", node.start - 1) + 1;
  const start = /^[\t ]*$/.test(text.slice(lineStart, node.start)) ? lineStart : node.start;
  const end = text.slice(node.end).match(/^,?\r?\n?/)?.[0].length ?? 0;
  return text.slice(0, start) + text.slice(node.end + end);
}

/** Whether `text` holds the oldest CLI's unmarked proxy, which reads the secret in its own hook. */
function isLegacyManagedProxy(text: string): boolean {
  return LEGACY_FINGERPRINTS.every((fingerprint) => {
    return text.includes(fingerprint);
  });
}

/**
 * `text` without the `/__nextgen` entry an earlier CLI wrote, marked or the oldest unmarked
 * shape. A `/__nextgen` entry that reads the project secret and is the developer's own throws,
 * since nothing here may rewrite it.
 */
function withoutManagedEntry(text: string): string {
  const proxy = propertyOf(propertyOf(rootOf(text), "server")?.value, "proxy")?.value;
  const entry = propertyOf(proxy, PROXY_PATH);
  if (entry === undefined) {
    return text;
  }
  const printed = text.slice(entry.start, entry.end);
  if (ANY_MANAGED_MARKER.test(printed) || isLegacyManagedProxy(text)) {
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
      const addsProxy = proxyConfig[PROXY_PATH] === undefined;
      if (addsProxy) {
        proxyConfig[PROXY_PATH] = builders.raw(proxyEntryCode(server));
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
  if (source.includes(`/* ${PROXY_MARKER} */`)) {
    return "applied";
  }
  if (ANY_MANAGED_MARKER.test(source) || isLegacyManagedProxy(source)) {
    return {
      outdated: "the /__nextgen proxy was written by an older CLI; doctor --fix replaces it",
    };
  }
  if (source.includes(PROXY_PATH)) {
    return { unknown: "its /__nextgen proxy is not the one zitadel setup writes" };
  }
  return "detached";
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
