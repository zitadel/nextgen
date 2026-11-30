import vue from '@vitejs/plugin-vue'
import {
  defineConfig,
  loadEnv as zitadelLoadEnv,
} from 'vite';

import { zitadelProxy } from './zitadel.js';

// https://vite.dev/config/
export default defineConfig({
  plugins: [vue()],

  server: {
    port: 3212,
    strictPort: true,

    proxy: zitadelProxy(
      zitadelLoadEnv("development", process.cwd(), "ZITADEL_"),
      "http://localhost:8312",
    ),
  },
})
