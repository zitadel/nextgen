import type { LoginEntryProps } from "./__tests__/login-entry";

declare module "vitest/browser" {
  interface BrowserCommands {
    renderBindHarness: () => Promise<string>;
    renderServerLogin: (props: LoginEntryProps) => Promise<string>;
  }
}
