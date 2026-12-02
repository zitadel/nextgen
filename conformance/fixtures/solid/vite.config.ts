import { defineConfig, loadEnv } from 'vite';
import solid from 'vite-plugin-solid'

export default defineConfig({
  plugins: [solid()],

  server: {
    port: 3214,
    strictPort: true,

    proxy: {
      '/__nextgen': /* zitadel:proxy:v5 */ {
        target: ((url) => {
        if (!URL.canParse(url) || !["http:", "https:"].includes(new URL(url).protocol)) {
          throw new Error(`ZITADEL_URL is not an http(s) URL: ${url}`);
        }
        return new URL(url).origin;
      })(loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_URL || "http://localhost:8314"),

        changeOrigin: true,
        xfwd: true,
        headers: { "X-Forwarded-Prefix": "/__nextgen" },
        rewrite: (path) => path.replace(/^\/__nextgen/, "").replace(/^(?!\/)/, "/"),
      },

      '/.well-known/oauth-authorization-server/__nextgen': /* zitadel:proxy:v5 */ {
        target: ((url) => {
        if (!URL.canParse(url) || !["http:", "https:"].includes(new URL(url).protocol)) {
          throw new Error(`ZITADEL_URL is not an http(s) URL: ${url}`);
        }
        return new URL(url).origin;
      })(loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_URL || "http://localhost:8314"),

        changeOrigin: true,
        xfwd: true,
        headers: { "X-Forwarded-Prefix": "/__nextgen" },
        rewrite: (path) => path.replace("/__nextgen", ""),
      },
    },
  },
})
