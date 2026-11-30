import { builders } from "magicast";

import { ZitadelError } from "@/lib/errors";
import { withLfLineEnds } from "./utils/line-ends";
import { configCandidates } from "./config-paths";
import type { FileOp } from "./file-writer/types";
import {
  PROXY_FILE,
  PROXY_PATH,
  PROXY_TYPES_FILE,
  buildZitadelFileOp,
  managedCopyOp,
} from "./proxy";
import { ConfigModule } from "./utils/config-module";

const METADATA_PATH = `/.well-known/oauth-authorization-server${PROXY_PATH}`;
const VITE_CONFIG_LABEL = "the Vite config (vite.config.*)";
const VITE_CONFIG_PATHS = configCandidates("vite.config");
/** The name the proxy call gives Vite's `loadEnv` when the config does not already import it. */
const LOAD_ENV_ALIAS = "zitadelLoadEnv";
/** The marker an entry written by an earlier CLI carries in its own text. */
const CLI_ENTRY_MARKER = /zitadel:proxy:v\d/;

/** The files a Vite app's proxy is made of: the proxy itself and its declaration. */
export const VITE_PROXY_FILES: ReadonlyArray<string> = [PROXY_FILE, PROXY_TYPES_FILE];

/**
 * The text an unmarked `/__nextgen` entry from the oldest CLI holds. Every fingerprint must
 * be present, and the bearer listener, before the entry counts as that CLI's and is cut.
 */
const LEGACY_FINGERPRINTS = [
  'loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_PROJECT_SECRET',
  'throw new Error("ZITADEL_PROJECT_SECRET is not set; add it to .env.local (zitadel setup writes it).")',
  "const bearer = `Bearer ${secret}`;",
];
const LEGACY_LISTENER =
  /(^[\t ]*)proxy\.on\("proxyReq", \(proxyReq\) => \{\r?\n\1 {2}proxyReq\.setHeader\("authorization", bearer\);\r?\n\1\}\);/m;

interface AstNode {
  readonly type: string;
  readonly start: number;
  readonly end: number;
  readonly key?: { readonly name?: string; readonly value?: unknown };
  readonly shorthand?: boolean;
  readonly value?: AstNode;
  readonly properties?: ReadonlyArray<AstNode>;
}

/** An import the proxy call needs: the names it is imported by, and from where. */
interface ProxyImport {
  readonly from: string;
  readonly imported: string;
  readonly local: string;
}

function textOf(source: string | undefined): string {
  if (source === undefined) {
    ConfigModule.open(source, VITE_CONFIG_LABEL);
  }
  return source ?? "";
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

function proxyPropertyOf(text: string): AstNode | undefined {
  return propertyOf(propertyOf(rootOf(text), "server")?.value, "proxy");
}

function proxyValueOf(text: string): AstNode | undefined {
  return proxyPropertyOf(text)?.value;
}

function cutProperty(text: string, node: AstNode): string {
  const lineStart = text.lastIndexOf("\n", node.start - 1) + 1;
  const start = /^[\t ]*$/.test(text.slice(lineStart, node.start)) ? lineStart : node.start;
  const end = text.slice(node.end).match(/^,?\r?\n?/)?.[0].length ?? 0;
  return text.slice(0, start) + text.slice(node.end + end);
}

/** Whether the config is the oldest CLI's, with its unmarked `/__nextgen` entry and no marked one. */
function isLegacyProxy(text: string): boolean {
  return (
    !CLI_ENTRY_MARKER.test(text) &&
    LEGACY_FINGERPRINTS.every((fingerprint) => {
      return text.includes(fingerprint);
    }) &&
    LEGACY_LISTENER.test(text)
  );
}

function withoutManagedEntries(text: string): string {
  const legacy = isLegacyProxy(text);
  const cleaned = [PROXY_PATH, METADATA_PATH].reduce((working, key) => {
    const entry = propertyOf(proxyValueOf(working), key);
    if (entry === undefined) {
      return working;
    }
    const marked = CLI_ENTRY_MARKER.test(working.slice(entry.start, entry.end));
    const unmarkedLegacy = legacy && key === PROXY_PATH;
    return marked || unmarkedLegacy ? cutProperty(working, entry) : working;
  }, text);
  const own = propertyOf(proxyValueOf(cleaned), PROXY_PATH);
  if (own && cleaned.slice(own.start, own.end).includes("ZITADEL_PROJECT_SECRET")) {
    throw new ZitadelError(
      "E_VALIDATION",
      "The Vite config has its own /__nextgen proxy that reads ZITADEL_PROJECT_SECRET",
      {
        hint: "Remove that entry from vite.config; `zitadel setup` now provides the proxy.",
        details: {},
      },
    );
  }
  return cleaned;
}

/** The local name the config gives Vite's `loadEnv`, when it already imports it. */
function loadEnvLocalOf(file: ConfigModule): string | undefined {
  return file.module.imports.$items.find((item) => {
    return item.from === "vite" && (item as { imported?: string }).imported === "loadEnv";
  })?.local;
}

function proxyCall(serverUrl: string, loadEnv: string): string {
  return `zitadelProxy(${loadEnv}("development", process.cwd(), "ZITADEL_"), ${JSON.stringify(serverUrl)})`;
}

/** The imports the proxy call needs that the config does not already hold. */
function missingImportsOf(file: ConfigModule, loadEnv: string | undefined): ProxyImport[] {
  const wanted: ProxyImport[] = [
    { from: `./${PROXY_FILE}`, imported: "zitadelProxy", local: "zitadelProxy" },
  ];
  if (loadEnv === undefined) {
    wanted.push({ from: "vite", imported: "loadEnv", local: LOAD_ENV_ALIAS });
  }
  return wanted.filter((imp) => {
    return !file.module.imports.$items.some((item) => {
      return item.local === imp.local && item.from === imp.from;
    });
  });
}

function attachedProxy(text: string, call: string): string {
  const property = proxyPropertyOf(text);
  const value = property?.value;
  if (!property || !value) {
    return text;
  }
  const printed = text.slice(value.start, value.end);
  if (printed.includes("zitadelProxy(")) {
    return text;
  }
  const lead = property.shorthand ? "proxy: " : "";
  const body = /^\{\s*\}$/.test(printed) ? call : `{ ...${call}, ...${printed} }`;
  return text.slice(0, value.start) + lead + body + text.slice(value.end);
}

/**
 * Builds the transform that imports the proxy file into the Vite config and spreads
 * it into `server.proxy`, and removes the proxy entries an earlier setup wrote into
 * the config itself. Sets the port when it is unset or still on the port the app is
 * moving off, sets the strict port when it is unset, and returns the source untouched
 * when nothing needs to change.
 */
export function viteProxyEdit(
  devPort: number,
  serverUrl: string,
  previousPort?: number,
): (source: string | undefined) => string {
  return (source) =>
    withLfLineEnds(textOf(source), (text) => {
      const cleaned = withoutManagedEntries(text);
      const file = ConfigModule.open(cleaned, VITE_CONFIG_LABEL);
      const config = file.exportedObject();
      config.server ??= {};
      const server = file.objectAt(config, "server");
      const movesPort =
        server.port === undefined ||
        (previousPort !== undefined && server.port === previousPort && devPort !== previousPort);
      if (movesPort) {
        server.port = devPort;
      }
      const pinsStrictPort = server.strictPort === undefined;
      if (pinsStrictPort) {
        server.strictPort = true;
      }
      const addsProxy = server.proxy === undefined;
      // Reuses the config's own `loadEnv`, so an import an earlier CLI left behind stays in use.
      const loadEnv = loadEnvLocalOf(file);
      const call = proxyCall(serverUrl, loadEnv ?? LOAD_ENV_ALIAS);
      server.proxy ??= builders.raw(call);
      const missingImports = missingImportsOf(file, loadEnv);
      // $append puts each import after the existing ones, so a leading directive such as
      // `/// <reference types="vitest/config" />` keeps its place at the top of the file.
      for (const imp of missingImports) {
        file.module.imports.$append({ ...imp });
      }
      const addsImport = missingImports.length > 0;
      const changed =
        cleaned !== text ||
        movesPort ||
        pinsStrictPort ||
        addsProxy ||
        addsImport ||
        attachedProxy(cleaned, call) !== cleaned;
      return changed ? attachedProxy(file.render(true), call) : cleaned;
    });
}

/** The file-ops that copy zitadel.js and its declaration. Only Vite typechecks the declaration. */
export function buildViteProxyFileOps(): ReadonlyArray<FileOp> {
  return [buildZitadelFileOp(), managedCopyOp(PROXY_TYPES_FILE)];
}

/** The file-op that wires the proxy into the Vite config, infrastructure the doctor's managed-files check owns. */
export function buildViteProxyOp(
  devPort: number,
  serverUrl: string,
  previousPort?: number,
): FileOp {
  return {
    kind: "edit",
    path: [...VITE_CONFIG_PATHS],
    edit: viteProxyEdit(devPort, serverUrl, previousPort),
    wiring: "infrastructure",
  };
}

/** Capability shared by the Vite-based patchers: the config wiring and the copied proxy files. */
export interface ViteSupport {
  viteProxyOp(devPort: number, serverUrl: string, previousPort?: number): FileOp;
  viteProxyFileOps(): ReadonlyArray<FileOp>;
}
