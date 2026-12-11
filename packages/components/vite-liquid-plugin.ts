import { readFileSync, realpathSync } from "node:fs";
import { dirname, isAbsolute, relative, resolve } from "node:path";

import type { Plugin } from "vite";

/**
 * The prefix that marks a module id as a Liquid template, so Vite's own loaders
 * leave the Liquid syntax alone.
 */
const PREFIX = "\0liquid:";

/**
 * The repository folder, resolved through links. The plugin serves no file
 * outside it.
 */
const REPOSITORY_ROOT = realpathSync(resolve(import.meta.dirname, "../.."));

/**
 * Vite and Rollup plugin that imports `.liquid` template files as
 * default-exported strings (`import tpl from "./file.liquid"`).
 *
 * `resolveId` tags `.liquid` imports with the `\0liquid:` prefix, then `load`
 * returns the file contents as a JavaScript default export. `load` serves only
 * a path that ends in `.liquid` and, with every link resolved, lies inside the
 * repository. A dev server request that names any other path after the prefix
 * reads nothing, because the plugin reads the file itself and Vite's own
 * file-access rules do not apply to it.
 *
 * Shared by every Vite-based consumer of `@zitadel/components` source: the
 * package's own `vitest.config.ts` and the Storybook dev server
 * (`apps/storybook/.storybook/main.ts`). The production build uses the rolldown
 * variant in `tsdown.config.ts`.
 *
 * @returns The plugin.
 */
export function liquidRaw(): Plugin {
  return {
    name: "liquid-raw",
    enforce: "pre",
    async resolveId(source, importer, options) {
      if (source.endsWith(".liquid") && importer) {
        if (source.startsWith(".")) {
          return `${PREFIX}${resolve(dirname(importer), source)}`;
        } else {
          const resolved = await this.resolve(source, importer, { ...options, skipSelf: true });
          return resolved ? `${PREFIX}${resolved.id}` : null;
        }
      } else {
        return null;
      }
    },
    load(id) {
      if (id.startsWith(PREFIX)) {
        const requestedPath = id.slice(PREFIX.length);
        if (requestedPath.endsWith(".liquid")) {
          const realPath = realpathSync(requestedPath);
          const pathFromRoot = relative(REPOSITORY_ROOT, realPath);
          if (pathFromRoot.startsWith("..") || isAbsolute(pathFromRoot)) {
            return null;
          } else {
            return `export default ${JSON.stringify(readFileSync(realPath, "utf-8"))};`;
          }
        } else {
          return null;
        }
      } else {
        return null;
      }
    },
  };
}
