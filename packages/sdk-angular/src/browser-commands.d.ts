export {};

declare module "vitest/browser" {
  interface BrowserCommands {
    renderServer: (
      template: string,
      bindings?: Readonly<Record<string, unknown>>,
    ) => Promise<string>;
    renderRoutedServer: () => Promise<string>;
    renderGuardedServer: (guard: "signedIn" | "signedOut") => Promise<string>;
  }
}
