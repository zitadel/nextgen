import { zitadelProxy } from './zitadel.js';
import react from '@vitejs/plugin-react'
import { defineConfig, loadEnv } from 'vite';

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],

  server: {
    port: 3210,
    strictPort: true,

    proxy: zitadelProxy(
      loadEnv("development", process.cwd(), "ZITADEL_"),
      "http://localhost:8310",
    ),
  },
})
