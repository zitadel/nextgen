import { zitadelProxy } from './zitadel.js';
import { defineConfig } from 'vite'
import solid from 'vite-plugin-solid'

export default defineConfig({
  plugins: [solid()],

  server: {
    port: 3214,
    strictPort: true,
    proxy: zitadelProxy(),
  },
})
