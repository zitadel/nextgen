import { qwikVite } from '@qwik.dev/core/optimizer'
import { defineConfig, loadEnv as zitadelLoadEnv } from 'vite';

import { zitadelProxy } from './zitadel.js';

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

    proxy: zitadelProxy(
      zitadelLoadEnv("development", process.cwd(), "ZITADEL_"),
      "http://localhost:8315",
    ),
  },
})
