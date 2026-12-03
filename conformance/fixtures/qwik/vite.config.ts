import { qwikVite } from '@qwik.dev/core/optimizer'
import { defineConfig, loadEnv } from 'vite';

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    qwikVite({
      csr: true,
    }),
  ],

  server: {
    port: 3215,
    strictPort: true,

    proxy: {
      '/__nextgen': /* zitadel:proxy:v5 */ {
        target: ((url) => {
        if (!URL.canParse(url) || !["http:", "https:"].includes(new URL(url).protocol)) {
          throw new Error(`ZITADEL_URL is not an http(s) URL: ${url}`);
        }
        return new URL(url).origin;
      })(loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_URL || "http://localhost:8315"),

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
      })(loadEnv("development", process.cwd(), "ZITADEL_").ZITADEL_URL || "http://localhost:8315"),

        changeOrigin: true,
        xfwd: true,
        headers: { "X-Forwarded-Prefix": "/__nextgen" },
        rewrite: (path) => path.replace("/__nextgen", ""),
      },
    },
  },
})
