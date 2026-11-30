import { readFileSync } from "node:fs";

import type { FileOp } from "./file-writer/types";

/**
 * The same-origin path the SDK widgets call (`configureZitadel({ proxyPath })`),
 * which every framework's dev proxy forwards to the backend. Framework-agnostic:
 * Vite (React/Vue), Angular's dev-server proxy, and Nuxt's server middleware all
 * key off the same prefix, so it lives here rather than in any one framework's
 * patcher.
 */
export const PROXY_PATH = "/__nextgen";

/** The shared dev proxy the CLI copies into the project root, beside the app's own files. */
export const PROXY_FILE = "zitadel.js";

/** Copies a file the CLI ships beside the patcher into the project, replacing whatever was there. */
export function copyOf(name: string): (source: string | undefined) => string {
  return () => readFileSync(new URL(name, import.meta.url), "utf8");
}

/** The file-op that copies zitadel.js into the project root. Both frameworks use it. */
export function buildZitadelFileOp(): FileOp {
  return { kind: "edit", path: PROXY_FILE, edit: copyOf(PROXY_FILE) };
}
