import type { ServerLoginProps } from "./__tests__/server-markup.node";

declare module "vitest/browser" {
  interface BrowserCommands {
    renderServerLogin: (props: ServerLoginProps) => Promise<string>;
    renderBindHarness: () => Promise<string>;
  }
}
