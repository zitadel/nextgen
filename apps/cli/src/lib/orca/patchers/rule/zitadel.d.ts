import type { IncomingMessage, ServerResponse } from "node:http";

export interface ZitadelProxyRequest {
  method?: string;
  path?: string;
  getHeader(name: string): string | number | string[] | undefined;
  setHeader(name: string, value: string): unknown;
  removeHeader(name: string): unknown;
}

export interface ZitadelProxyResponse {
  headers: Record<string, string | string[] | undefined>;
}

export interface ZitadelProxyEntry {
  target: string;
  changeOrigin: boolean;
  xfwd: boolean;
  rewrite: (path: string) => string;
  pathRewrite: (path: string) => string;
  bypass: (req: IncomingMessage, res: ServerResponse) => false | undefined;
  onProxyReq: (proxyReq: ZitadelProxyRequest, req: IncomingMessage) => void;
  onProxyRes: (proxyRes: ZitadelProxyResponse, req: IncomingMessage) => void;
  configure: (proxy: { on(event: string, listener: (...args: never[]) => void): unknown }) => void;
}

export declare function zitadelProxy(env: Record<string, string | undefined>): {
  "/__nextgen": ZitadelProxyEntry;
  "/.well-known/oauth-authorization-server/__nextgen": ZitadelProxyEntry;
};
