// zitadel-cli: managed-file v1
import type { IncomingMessage } from "node:http";
import type { ProxyOptions } from "vite";

export interface ZitadelProxyResponse {
  headers: Record<string, string | string[] | undefined>;
}

export interface ZitadelProxyServer {
  on(
    event: "proxyRes",
    listener: (proxyRes: ZitadelProxyResponse, req: IncomingMessage) => void,
  ): unknown;
}

export interface ZitadelProxyEntry extends Omit<ProxyOptions, "configure"> {
  target: string;
  rewrite: NonNullable<ProxyOptions["rewrite"]>;
  bypass: NonNullable<ProxyOptions["bypass"]>;
  configure: (proxy: ZitadelProxyServer) => void;
}

export declare function zitadelProxy(
  env: Record<string, string | undefined>,
  fallbackUrl?: string,
): {
  "/__nextgen": ZitadelProxyEntry;
  "/.well-known/oauth-authorization-server/__nextgen": ZitadelProxyEntry;
};
