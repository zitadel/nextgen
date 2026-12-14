import { fumadocsMdx } from "fumadocs-mdx/vite";
import story from "@fumadocs/story/vite";
import { defineConfig } from "vite";
import vinext from "vinext";
import { cloudflare } from "@cloudflare/vite-plugin";
export default defineConfig({
  define: { "process.env.CF_SITE_ORIGIN": JSON.stringify(process.env.CF_SITE_ORIGIN) },
  plugins: [
    fumadocsMdx({ forcedConfig: {}, index: false, macro: { include: /lib\/source\.ts$/ } }),
    story(),
    vinext(),
    cloudflare({
      viteEnvironment: {
        name: "rsc",
        childEnvironments: ["ssr"],
      },
    }),
  ],
});
