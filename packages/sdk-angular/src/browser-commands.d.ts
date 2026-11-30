export {};

declare module "vitest/browser" {
  interface BrowserCommands {
    loadServer: () => Promise<void>;
    renderServer: (template: string) => Promise<string>;
  }
}
