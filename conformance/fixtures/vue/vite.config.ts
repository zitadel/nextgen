import { zitadelProxy } from './zitadel.js';
import vue from '@vitejs/plugin-vue'
import { defineConfig, loadEnv } from 'vite';

// https://vite.dev/config/
export default defineConfig({
  plugins: [vue()],

  server: {
    port: 3212,
    strictPort: true,

    proxy: zitadelProxy(
      loadEnv("development", process.cwd(), "ZITADEL_"),
      "http://localhost:8312",
    ),
  },
})
