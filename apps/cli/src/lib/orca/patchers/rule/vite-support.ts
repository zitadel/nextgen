import { readFileSync } from "node:fs";

import { builders } from "magicast";

import { ZitadelError } from "@/lib/errors";
import { withLfLineEnds } from "./utils/line-ends";
import { configCandidates } from "./config-paths";
import type { FileOp } from "./file-writer/types";
import { PROXY_PATH } from "./proxy";
import { ConfigModule } from "./utils/config-module";

const PROXY_FILE = "zitadel.js";
const TYPES_FILE = "zitadel.d.ts";
const METADATA_PATH = "/.well-known/oauth-authorization-server/__nextgen";
const VITE_CONFIG_LABEL = "the Vite config (vite.config.*)";
const VITE_CONFIG_PATHS = configCandidates("vite.config");
function proxyCall(serverUrl: string): string {
  return `zitadelProxy(zitadelLoadEnv("development", process.cwd(), "ZITADEL_"), ${JSON.stringify(serverUrl)})`;
}
const PROXY_IMPORTS = [
  { from: `./${PROXY_FILE}`, imported: "zitadelProxy", local: "zitadelProxy" },
  { from: "vite", imported: "loadEnv", local: "zitadelLoadEnv" },
];

interface AstNode {
  readonly type: string;
  readonly start: number;
  readonly end: number;
  readonly key?: { readonly name?: string; readonly value?: unknown };
  readonly shorthand?: boolean;
  readonly value?: AstNode;
  readonly properties?: ReadonlyArray<AstNode>;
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

function withoutManagedEntries(text: string): string {
  const cleaned = [PROXY_PATH, METADATA_PATH].reduce((working, key) => {
    const entry = propertyOf(proxyValueOf(working), key);
    const managed =
      entry !== undefined && /zitadel:proxy:v\d/.test(working.slice(entry.start, entry.end));
    return managed ? cutProperty(working, entry) : working;
  }, text);
  const own = propertyOf(proxyValueOf(cleaned), PROXY_PATH);
  if (own && cleaned.slice(own.start, own.end).includes("ZITADEL_PROJECT_SECRET")) {
    throw new ZitadelError(
      "E_VALIDATION",
      "The Vite config has its own /__nextgen proxy that reads ZITADEL_PROJECT_SECRET",
      {
        hint: "Remove that entry from vite.config; zitadel setup now provides the proxy.",
        details: {},
      },
    );
  }
  return cleaned;
}

function attachedProxy(text: string, serverUrl: string): string {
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
  const call = proxyCall(serverUrl);
  const body = /^\{\s*\}$/.test(printed) ? call : `{ ...${call}, ...${printed} }`;
  return text.slice(0, value.start) + lead + body + text.slice(value.end);
}

/**
 * Builds the transform that imports the proxy file into the Vite config and spreads
 * it into `server.proxy`, and removes the proxy entries an earlier setup wrote into
 * the config itself. Sets the port and strict port when they are unset, and returns
 * the source untouched when nothing needs to change.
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
      server.proxy ??= builders.raw(proxyCall(serverUrl));
      const missingImports = PROXY_IMPORTS.filter((imp) => {
        return !file.module.imports.$items.some(
          (item) => item.local === imp.local && item.from === imp.from,
        );
      });
      for (const imp of missingImports) {
        file.module.imports.$add({ ...imp });
      }
      const addsImport = missingImports.length > 0;
      const changed =
        cleaned !== text ||
        movesPort ||
        pinsStrictPort ||
        addsProxy ||
        addsImport ||
        attachedProxy(cleaned, serverUrl) !== cleaned;
      return changed ? attachedProxy(file.render(true), serverUrl) : cleaned;
    });
}

/** Copies a file the CLI ships beside the patcher into the project, replacing whatever was there. */
function copyOf(name: string): (source: string | undefined) => string {
  return () => readFileSync(new URL(name, import.meta.url), "utf8");
}

/** The file-op that copies zitadel.js into the project root. Both frameworks use it. */
export function buildZitadelFileOp(): FileOp {
  return { kind: "edit", path: PROXY_FILE, edit: copyOf(PROXY_FILE) };
}

/** The file-ops that copy zitadel.js and its declaration. Only Vite typechecks the declaration. */
export function buildViteProxyFileOps(): ReadonlyArray<FileOp> {
  return [buildZitadelFileOp(), { kind: "edit", path: TYPES_FILE, edit: copyOf(TYPES_FILE) }];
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
