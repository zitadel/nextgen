import { zitadelProxy } from './zitadel.js';
import {
  defineConfig,
  loadEnv as zitadelLoadEnv,
} from 'vite';
import solid from 'vite-plugin-solid'

export default defineConfig({
  plugins: [solid()],

  server: {
    port: 3214,
    strictPort: true,

    proxy: zitadelProxy(
      zitadelLoadEnv("development", process.cwd(), "ZITADEL_"),
      "http://localhost:8314",
    ),
  },
})
