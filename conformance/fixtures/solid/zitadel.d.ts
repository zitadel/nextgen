import type { IncomingMessage } from "node:http";
import type { ProxyOptions } from "vite";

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

export interface ZitadelProxyEntry extends ProxyOptions {
  target: string;
  rewrite: NonNullable<ProxyOptions["rewrite"]>;
  bypass: NonNullable<ProxyOptions["bypass"]>;
  configure: NonNullable<ProxyOptions["configure"]>;
  onProxyReq: (proxyReq: ZitadelProxyRequest, req: IncomingMessage) => void;
  onProxyRes: (proxyRes: ZitadelProxyResponse, req: IncomingMessage) => void;
}

export declare function zitadelProxy(
  env: Record<string, string | undefined>,
  fallbackUrl?: string,
): {
  "/__nextgen": ZitadelProxyEntry;
  "/.well-known/oauth-authorization-server/__nextgen": ZitadelProxyEntry;
};
