import { resolve } from "node:path";

import type { Plugin } from "vite";
import { describe, expect, it } from "vitest";

import { liquidRaw } from "../vite-liquid-plugin.ts";

/**
 * Call a plugin hook the way Vite does, whether it is a function or an object.
 *
 * @param hook - The hook as the plugin declares it.
 * @returns The hook's function.
 */
function callable(hook: unknown): (...args: unknown[]) => unknown {
  if (typeof hook === "function") {
    return hook as (...args: unknown[]) => unknown;
  }
  return (hook as { handler: (...args: unknown[]) => unknown }).handler;
}

/**
 * Run the plugin's `resolveId` for a relative import.
 *
 * @param plugin - The plugin.
 * @param source - The import specifier.
 * @param importer - The importing file.
 * @returns The id the plugin issued, or null.
 */
async function resolved(plugin: Plugin, source: string, importer: string): Promise<unknown> {
  return callable(plugin.resolveId).call({}, source, importer, {});
}

/**
 * Run the plugin's `load` for an id.
 *
 * @param plugin - The plugin.
 * @param id - The module id.
 * @returns The module code, or null.
 */
function loaded(plugin: Plugin, id: string): unknown {
  return callable(plugin.load).call({}, id);
}

describe("liquidRaw", () => {
  it("serves a template it resolved as a default-exported string", async () => {
    const plugin = liquidRaw();
    const importer = resolve(import.meta.dirname, "orchestrator/liquid.ts");

    const id = (await resolved(plugin, "./templates/default.liquid", importer)) as string;

    expect(loaded(plugin, id)).toMatch(/^export default ".+";$/s);
  });

  it("serves nothing for a path it never resolved, such as a system file", () => {
    const plugin = liquidRaw();

    expect(loaded(plugin, "\0liquid:/etc/hosts")).toBeNull();
  });

  it("serves nothing for a path with the prefix that does not end in .liquid", () => {
    const plugin = liquidRaw();

    expect(loaded(plugin, `\0liquid:${resolve(import.meta.dirname, "liquid.d.ts")}`)).toBeNull();
  });
});
