import { defineConfig } from "@playwright/test";
import { conformanceConfig } from "@zitadel/conformance/config";
import type { AppEnvTemplate } from "@zitadel/testing/playwright";

// What the app setup wrote reads: src/middleware.ts takes ZITADEL_URL,
// ZITADEL_PROJECT_ID and ZITADEL_PROJECT_SECRET from astro:env/server (which
// Astro fills from the process environment in dev), and the pages take
// PUBLIC_ZITADEL_PROJECT_ID. The kit has no Astro template yet; this is it.
const astroAppEnv: AppEnvTemplate = {
  ZITADEL_URL: "baseUrl",
  ZITADEL_PROJECT_ID: "projectId",
  ZITADEL_PROJECT_SECRET: "projectSecret",
  PUBLIC_ZITADEL_PROJECT_ID: "projectId",
};

export default defineConfig(
  conformanceConfig({ configDir: import.meta.dirname, env: astroAppEnv }),
);
