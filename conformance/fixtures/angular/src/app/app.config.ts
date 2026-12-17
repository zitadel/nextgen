import { ApplicationConfig, provideBrowserGlobalErrorListeners } from '@angular/core';
import { provideRouter } from '@angular/router';
import { provideZitadel } from '@zitadel/sdk-angular';
import { routes } from './app.routes';
// zitadel-ng.cjs writes this module from .env.local before the app builds.
import { ZITADEL_PROJECT_ID, ZITADEL_PUBLISHABLE_KEY } from './zitadel-project';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    provideZitadel({
      projectId: ZITADEL_PROJECT_ID,
      publishableKey: ZITADEL_PUBLISHABLE_KEY,
      proxyPath: '/__nextgen',
    }),
    provideRouter(routes),
  ],
};
