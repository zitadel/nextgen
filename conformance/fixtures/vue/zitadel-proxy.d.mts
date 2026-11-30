// zitadel-cli: managed-file v1
import type { ProxyOptions } from "vite";

/** The dev proxy entries of the app, keyed by path, for `server.proxy`. */
export declare function zitadelProxy(): Record<string, ProxyOptions>;
