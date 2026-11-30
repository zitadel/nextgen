import { zitadelProxy } from './zitadel-proxy.mjs';
import { qwikVite } from '@qwik.dev/core/optimizer'
import { defineConfig } from 'vite'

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
    proxy: zitadelProxy(),
  },
})
