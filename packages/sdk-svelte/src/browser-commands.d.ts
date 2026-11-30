import type { ServerLoginProps } from "./server-markup.node";

declare module "vitest/browser" {
  interface BrowserCommands {
    loadServerLogin: () => Promise<void>;
    renderServerLogin: (props: ServerLoginProps) => Promise<string>;
  }
}
