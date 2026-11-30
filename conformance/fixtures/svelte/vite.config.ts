import { svelte } from '@sveltejs/vite-plugin-svelte'
import { defineConfig, loadEnv as zitadelLoadEnv } from 'vite';

import { zitadelProxy } from './zitadel.js';

// https://vite.dev/config/
export default defineConfig({
  plugins: [svelte()],

  server: {
    port: 3213,
    strictPort: true,

    proxy: zitadelProxy(
      zitadelLoadEnv("development", process.cwd(), "ZITADEL_"),
      "http://localhost:8313",
    ),
  },
})
