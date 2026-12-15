import { zitadelMiddleware } from '@zitadel/sdk-next/middleware';
import type { NextRequest } from 'next/server';

export function proxy(req: NextRequest) {
  return zitadelMiddleware(req, {
    url: process.env.ZITADEL_URL,
    protectedRoutes: ['/account*'],
    loginPath: '/login',
  });
}

export const config = { matcher: ['/((?!_next/static|_next/image|favicon.ico).*)'] };
