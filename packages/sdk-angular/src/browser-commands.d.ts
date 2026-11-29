export {};

declare module "vitest/browser" {
  interface BrowserCommands {
    renderServer: (template: string) => Promise<string>;
  }
}
