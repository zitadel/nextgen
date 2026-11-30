import { readFileSync } from "node:fs";

import { ManagedFile } from "@/lib/orca/managed-file";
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

/** The declaration of {@link PROXY_FILE}, which only Vite's typecheck reads. */
export const PROXY_TYPES_FILE = "zitadel.d.ts";

/** Normalises the line ends a checkout may have given a shipped file, for comparison. */
function lf(text: string): string {
  return text.replace(/\r\n/g, "\n");
}

/**
 * The file-op that copies one of the CLI's shared files into the project root, the
 * managed proxy and its declaration. It replaces a file the CLI wrote, refuses one it
 * did not (`E_CONFLICT` unless `--force`), and is a wiring the doctor verifies: the
 * config that imports the file reads as broken when the file is gone or not the CLI's.
 */
export function managedCopyOp(name: string): FileOp {
  const contents = lf(readFileSync(new URL(name, import.meta.url), "utf8"));
  return {
    kind: "edit",
    path: name,
    edit: () => contents,
    managed: true,
    overwrites: true,
    wiring: "infrastructure",
    verify: (source) => {
      if (lf(source) === contents) {
        return "applied";
      }
      return new ManagedFile(source).isManaged()
        ? { outdated: `${name} was written by an older CLI; doctor --fix replaces it` }
        : "detached";
    },
  };
}

/** The file-op that copies zitadel.js into the project root. Both frameworks use it. */
export function buildZitadelFileOp(): FileOp {
  return managedCopyOp(PROXY_FILE);
}
