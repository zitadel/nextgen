import { defineConfig } from "vitest/config";

import { baseTest } from "@zitadel/vitest-config";

export default defineConfig({
  cacheDir: ".vitest",
  // Next.js keeps JSX as written (tsconfig.app.json `jsx: preserve`), which Vite cannot
  // analyze, so coverage would read the .tsx files no spec loads as raw source, fail to
  // parse them and leave them out. Compile JSX here, as the Next build does.
  oxc: { jsx: { runtime: "automatic" } },
  test: {
    ...baseTest,
    name: "@zitadel/website",
    environment: "node",
    // A Next.js app keeps its code under app/, not src/.
    include: ["app/**/*.spec.ts"],
    coverage: { ...baseTest.coverage, include: ["app/**/*.{ts,tsx}"] },
  },
});
