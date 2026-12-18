import { qwikVite } from "@qwik.dev/core/optimizer";
import { playwright } from "@vitest/browser-playwright";
import { apiMockPublicDir } from "@zitadel/api-mock/public-dir";
import { defineConfig } from "vitest/config";

import { baseTest, edgeProject, edgeSpecs } from "@zitadel/vitest-config";
import {
  renderBindHarness,
  renderServerLogin,
  renderSessionComponents,
} from "./src/__tests__/server-markup.ts";

/**
 * Two projects in one config:
 *
 * - `browser` (Chromium via Playwright): the wrappers as a Qwik app runs them
 *   on the client. Qwik 2's client `render` locates its root through a
 *   `[q:container]` attribute selector that jsdom's selector engine cannot
 *   match, and the widgets wrap real Lit custom elements that only upgrade in a
 *   real DOM, so a browser is the only environment where `render`, element
 *   upgrade, and native custom events behave as they do in production.
 * - `node`: `*.ssr.test.tsx` imports the component source (`./index`) and
 *   renders it with `renderToString`, as Qwik Router does on the server. It
 *   checks the markup the components write.
 *
 * The project that renders through a framework's server build boots it on first use, which
 * outruns the default per-test budget on a cold machine, so that project raises `testTimeout`.
 */
export default defineConfig({
  cacheDir: ".vitest",
  test: {
    ...baseTest,
    // shortcut: its `test` script runs without `--coverage`, because v8's remapping
    // crashes on the Qwik optimizer's output (ast-v8-to-istanbul 1.0.7, "reading 'meta'")
    // and fails every run; add it back once a coverage-v8 release maps Qwik's sources.
    name: "@zitadel/sdk-qwik",
    projects: [
      {
        // Each project is its own Vite instance, so each gets its own cacheDir.
        cacheDir: ".vitest/browser",
        // Vite's dependency scan compiles JSX itself, for React unless told
        // otherwise (it reads neither the tsconfig nor qwikVite). Then
        // `react/jsx-dev-runtime` fails to resolve, nothing is pre-bundled, and
        // Vite reloads Chromium mid-run for each dependency it finds late.
        optimizeDeps: {
          rolldownOptions: { transform: { jsx: { importSource: "@qwik.dev/core" } } },
        },
        // Serves api-mock's `mockServiceWorker.js` from the test origin, where the
        // MSW worker started by the `@zitadel/api-mock/vitest-browser` fixture registers it.
        publicDir: apiMockPublicDir,
        plugins: [qwikVite()],
        resolve: {
          // Use the browser build so Qwik's client `render()` resolves correctly.
          conditions: ["browser"],
        },
        test: {
          name: "browser",
          testTimeout: 60_000,
          // A widget loads its template engine and locale on its first render, which on a cold
          // run has taken seconds, so every wait allows 30 s, inside the 60 s per-test budget.
          expect: { poll: { timeout: 30_000 } },
          globals: true,
          setupFiles: ["src/test-setup.ts"],
          include: ["src/**/*.test.{ts,tsx}"],
          exclude: ["src/__tests__/**/*.ssr.test.tsx", "src/__tests__/**/*.node.test.*", edgeSpecs],
          browser: {
            enabled: true,
            provider: playwright(),
            headless: true,
            instances: [{ browser: "chromium" }],
            // Node-side helpers a browser spec calls through `commands`.
            commands: { renderServerLogin, renderBindHarness, renderSessionComponents },
          },
        },
      },
      {
        cacheDir: ".vitest/node",
        plugins: [qwikVite()],
        test: {
          name: "node",
          globals: true,
          environment: "node",
          include: ["src/__tests__/**/*.ssr.test.tsx", "src/__tests__/**/*.node.test.*"],
        },
      },
      // Runs the edge specs in the edge-runtime VM; see edgeProject in vitest.shared.mjs.
      edgeProject({
        root: import.meta.dirname,
        // Qwik keeps its request context in an AsyncLocalStorage, which Workers
        // (`nodejs_compat`) and Vercel Edge both provide.
        polyfilledPackages: ["@qwik.dev/core"],
        plugins: [qwikVite()],
      }),
    ],
  },
});
