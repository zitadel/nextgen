import { zitadelProxy } from './zitadel.js';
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

    proxy: zitadelProxy(
      loadEnv("development", process.cwd(), "ZITADEL_"),
      "http://localhost:8315",
    ),
  },
})
