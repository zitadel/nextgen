import type { ServerLoginProps } from "./server-markup.node";

declare module "vitest/browser" {
  interface BrowserCommands {
    renderServerLogin: (props: ServerLoginProps) => Promise<string>;
  }
}
