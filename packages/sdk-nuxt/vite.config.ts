import nuxtModule from "@mridang/vite-plugin-nuxt-module";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [
    nuxtModule({
      entry: {
        index: "src/index.ts",
        server: "src/server.ts",
        client: "src/client.ts",
        components: "src/components.ts",
      },
      extension: ".mjs",
    }),
  ],
});
