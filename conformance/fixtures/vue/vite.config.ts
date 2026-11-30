import { zitadelProxy } from './zitadel-proxy.mjs';
import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [vue()],

  server: {
    port: 3212,
    strictPort: true,
    proxy: zitadelProxy(),
  },
})
