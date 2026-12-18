import { defineConfig } from "@playwright/test";
import { conformanceConfig } from "@zitadel/conformance/config";
import type { AppEnvTemplate } from "@zitadel/testing/playwright";

// What the app setup wrote reads: app/router.ts takes ZITADEL_URL,
// ZITADEL_PROJECT_ID and ZITADEL_PROJECT_SECRET from the process environment,
// and the document hands the project id to the browser. The kit has no Remix
// template yet; this is it.
const remixAppEnv: AppEnvTemplate = {
  ZITADEL_URL: "baseUrl",
  ZITADEL_PROJECT_ID: "projectId",
  ZITADEL_PROJECT_SECRET: "projectSecret",
};

export default defineConfig(
  conformanceConfig({ configDir: import.meta.dirname, env: remixAppEnv }),
);
