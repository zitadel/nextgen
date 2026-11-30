import { zitadelProxy } from './zitadel.js';
import { defineConfig, loadEnv } from 'vite';
import solid from 'vite-plugin-solid'

export default defineConfig({
  plugins: [solid()],

  server: {
    port: 3214,
    strictPort: true,

    proxy: zitadelProxy(
      loadEnv("development", process.cwd(), "ZITADEL_"),
      "http://localhost:8314",
    ),
  },
})
