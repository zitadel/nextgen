import node from "@astrojs/node";
import { defineConfig, envField } from "astro/config";

export default defineConfig({
  output: "server",
  adapter: node({ mode: "standalone" }),
  server: { port: 3222 },
  env: {
    schema: {
      ZITADEL_URL: envField.string({ context: "server", access: "secret" }),
      ZITADEL_PROJECT_SECRET: envField.string({ context: "server", access: "secret" }),
      ZITADEL_PROJECT_ID: envField.string({ context: "server", access: "secret" }),
    },
  },
});
