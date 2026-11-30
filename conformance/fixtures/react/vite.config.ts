import { zitadelProxy } from './zitadel-proxy.mjs';
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],

  server: {
    port: 3210,
    strictPort: true,
    proxy: zitadelProxy(),
  },
})
