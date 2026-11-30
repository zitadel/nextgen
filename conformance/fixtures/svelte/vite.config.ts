import { zitadelProxy } from './zitadel-proxy.mjs';
import { svelte } from '@sveltejs/vite-plugin-svelte'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [svelte()],

  server: {
    port: 3213,
    strictPort: true,
    proxy: zitadelProxy(),
  },
})
