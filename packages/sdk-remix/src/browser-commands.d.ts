import type { LoginEntryProps } from "./__tests__/login-entry";

declare module "vitest/browser" {
  interface BrowserCommands {
    renderServerLogin: (props: LoginEntryProps) => Promise<string>;
  }
}
