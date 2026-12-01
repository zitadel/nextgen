export {};

declare module "vitest/browser" {
  interface BrowserCommands {
    renderServer: (
      template: string,
      bindings?: Readonly<Record<string, unknown>>,
    ) => Promise<string>;
  }
}
