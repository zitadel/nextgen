import { createApp } from 'vue'
import { zitadel } from '@zitadel/sdk-vue'
import './style.css'
import App from './App.vue'

createApp(App)
  .use(zitadel({
    projectId: import.meta.env.VITE_ZITADEL_PROJECT_ID,
    publishableKey: import.meta.env.VITE_ZITADEL_PUBLISHABLE_KEY,
    proxyPath: '/__nextgen',
  }))
  .mount('#app')
