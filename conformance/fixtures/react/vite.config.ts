import react from '@vitejs/plugin-react'
import { defineConfig, loadEnv as zitadelLoadEnv } from 'vite';

import { zitadelProxy } from './zitadel.js';

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],

  server: {
    port: 3210,
    strictPort: true,

    proxy: zitadelProxy(
      zitadelLoadEnv("development", process.cwd(), "ZITADEL_"),
      "http://localhost:8310",
    ),
  },
})
