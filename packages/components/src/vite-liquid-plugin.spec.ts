import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";

import type { Plugin } from "vite";
import { describe, expect, it } from "vitest";

import { liquidRaw } from "../vite-liquid-plugin.ts";

/**
 * A plugin hook as Vite calls it, whether it is declared as a function or as an
 * object with a handler.
 *
 * @param hook - The hook as the plugin declares it.
 * @returns The hook's function.
 */
function callable(hook: unknown): (...args: unknown[]) => unknown {
  return typeof hook === "function"
    ? (hook as (...args: unknown[]) => unknown)
    : (hook as { handler: (...args: unknown[]) => unknown }).handler;
}

/**
 * Run the plugin's `load` hook for a module id.
 *
 * @param plugin - The plugin.
 * @param id - The module id.
 * @returns The module code, or null when the plugin serves nothing.
 */
function loaded(plugin: Plugin, id: string): unknown {
  return callable(plugin.load).call({}, id);
}

describe("liquidRaw", () => {
  it("serves a template in the repository as a default-exported string", async () => {
    const plugin = liquidRaw();
    const importer = resolve(import.meta.dirname, "orchestrator/liquid.ts");

    const id = await callable(plugin.resolveId).call(
      {},
      "./templates/default.liquid",
      importer,
      {},
    );

    expect(loaded(plugin, id as string)).toMatch(/^export default ".+";$/s);
  });

  it("serves nothing for a system file named after the prefix", () => {
    expect(loaded(liquidRaw(), "\0liquid:/etc/hosts")).toBeNull();
  });

  it("serves nothing for a file in the repository that is not a template", () => {
    const path = resolve(import.meta.dirname, "liquid.d.ts");

    expect(loaded(liquidRaw(), `\0liquid:${path}`)).toBeNull();
  });

  it("serves nothing for a template outside the repository", () => {
    const path = join(mkdtempSync(join(tmpdir(), "liquid-")), "outside.liquid");
    writeFileSync(path, "{{ secret }}");

    expect(loaded(liquidRaw(), `\0liquid:${path}`)).toBeNull();
  });
});
