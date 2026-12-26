import { playwright } from "@vitest/browser-playwright";
import angular from "@analogjs/vite-plugin-angular";
import linkerPlugin from "@angular/compiler-cli/linker/babel";
import { transformAsync } from "@babel/core";
import { fileURLToPath } from "node:url";
import { defineConfig, type Plugin } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";

import {
  renderServerMarkup,
  renderRoutedMarkup,
  runGuardOnServer,
} from "./src/__tests__/server-render.command";

/**
 * Finishes the partially compiled Angular code in the edge project, the step
 * the Angular CLI performs in a consumer's build: the published package and
 * `@angular/*` ship declarations (`ɵɵngDeclare*`) that the linker turns into
 * code, because the edge VM disallows compiling them at run time.
 *
 * `@babel/core` is pinned exactly to the version `@angular/compiler-cli` pins,
 * so the linker plugin is typed against the Babel that runs it.
 */
function angularLinker(): Plugin {
  return {
    name: "angular-linker",
    async transform(code, id) {
      if (!code.includes("ɵɵngDeclare")) return null;
      const result = await transformAsync(code, {
        filename: id,
        configFile: false,
        babelrc: false,
        sourceMaps: false,
        plugins: [linkerPlugin],
      });
      return result?.code ? { code: result.code, map: null } : null;
    },
  };
}

const alias = {
  "@zitadel/sdk-angular": fileURLToPath(new URL("./dist/index.js", import.meta.url)),
};

/**
 * The browser project renders through the Angular server build, which it boots on first use, and
 * a cold boot outruns the default per-test budget, so that project raises `testTimeout`. The page
 * can stall just as long in the cleanup hook Angular runs before each test, so `hookTimeout`
 * matches it.
 */
export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    globalSetup: ["@zitadel/vitest-config/server-build"],
    name: "@zitadel/sdk-angular",
    projects: [
      {
        cacheDir: ".vitest/browser",
        plugins: [
          angular({
            tsconfig: fileURLToPath(new URL("./tsconfig.spec.json", import.meta.url)),
          }),
        ],
        test: {
          name: "browser",
          testTimeout: 60_000,
          hookTimeout: 60_000,
          // A widget loads its template engine and locale on its first render, which on a cold
          // run has taken seconds, so every wait allows 30 s, inside the 60 s per-test budget.
          expect: { poll: { timeout: 30_000 } },
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: ["src/**/*.test.{ts,tsx}"],
          exclude: [edgeSpecs, "src/__tests__/**/*.node.test.*"],
          browser: {
            enabled: true,
            provider: playwright(),
            headless: true,
            instances: [{ browser: "chromium" }],
            commands: {
              renderServer: (_context, template, bindings) =>
                renderServerMarkup(template, bindings),
              renderGuardedServer: (_context, guard) => runGuardOnServer(guard),
              renderRoutedServer: () => renderRoutedMarkup(),
            },
          },
        },
      },
      {
        cacheDir: ".vitest/node",
        test: {
          name: "node",
          globals: true,
          include: ["src/__tests__/**/*.node.test.*"],
        },
      },
      // Runs the edge specs in the edge-runtime VM; see edgeProject in vitest.shared.mjs.
      edgeProject({
        root: import.meta.dirname,
        alias,
        plugins: [angularLinker()],
      }),
    ],
  },
});
